package realtime

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"

	"dockrunner_backend/pkg/keycloak"
)

// testKeycloak поднимает JWKS/discovery-заглушку: токены подписываются RSA-ключом
// теста, verifier ходит в неё как в настоящий Keycloak.
type testKeycloak struct {
	server *httptest.Server
	key    *rsa.PrivateKey
}

func newTestKeycloak(t *testing.T) *testKeycloak {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	kc := &testKeycloak{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/test/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":   kc.server.URL + "/realms/test",
			"jwks_uri": kc.server.URL + "/realms/test/certs",
		})
	})
	mux.HandleFunc("/realms/test/certs", func(w http.ResponseWriter, _ *http.Request) {
		pub := key.Public().(*rsa.PublicKey)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{{
				"kty": "RSA",
				"kid": "test",
				"alg": "RS256",
				"use": "sig",
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			}},
		})
	})
	kc.server = httptest.NewServer(mux)
	t.Cleanup(kc.server.Close)
	return kc
}

func (kc *testKeycloak) verifier() *keycloak.Verifier {
	return keycloak.NewVerifier(kc.server.URL, "test", "dockrunner-panel")
}

func testToken(t *testing.T, kc *testKeycloak, login, role string) string {
	t.Helper()
	claims := keycloak.Claims{
		PreferredUsername: login,
		Azp:               "dockrunner-panel",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    kc.server.URL + "/realms/test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}
	claims.RealmAccess.Roles = []string{role}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "test"
	signed, err := token.SignedString(kc.key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func dial(t *testing.T, serverURL, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/ws?token=" + url.QueryEscape(token)
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func TestStreamDeliversOwnerEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	kc := newTestKeycloak(t)

	hub := NewHub(zap.NewNop())
	router := gin.New()
	router.GET("/ws", NewHandler(hub, zap.NewNop(), kc.verifier()).Stream)
	server := httptest.NewServer(router)
	defer server.Close()

	conn := dial(t, server.URL, testToken(t, kc, "alice", "user"))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Accept() completes before register(), so give the handler a moment.
	time.Sleep(50 * time.Millisecond)
	hub.Emit("container.updated", TopicContainers, "alice", map[string]any{"id": "c1", "status": "running"})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	var event Event
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if event.Type != "container.updated" || event.Topic != TopicContainers {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestStreamFiltersForeignOwnerEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	kc := newTestKeycloak(t)

	hub := NewHub(zap.NewNop())
	router := gin.New()
	router.GET("/ws", NewHandler(hub, zap.NewNop(), kc.verifier()).Stream)
	server := httptest.NewServer(router)
	defer server.Close()

	conn := dial(t, server.URL, testToken(t, kc, "alice", "user"))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	time.Sleep(50 * time.Millisecond)

	hub.Emit("container.updated", TopicContainers, "bob", map[string]any{"id": "c2"})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("foreign owner's event must not be delivered")
	}
}
