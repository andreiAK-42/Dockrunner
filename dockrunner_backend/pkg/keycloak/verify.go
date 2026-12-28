package keycloak

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims — claims access-токена Keycloak, нужные панели.
type Claims struct {
	Sub               string `json:"sub"`
	PreferredUsername string `json:"preferred_username"`
	Azp               string `json:"azp"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	Plan        string `json:"plan"`
	PlanExpires string `json:"planExpires"`
	jwt.RegisteredClaims
}

func (c *Claims) HasRole(role string) bool {
	for _, r := range c.RealmAccess.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// Verifier валидирует access-токены Keycloak по JWKS (RS256).
// Discovery и ключи тянутся лениво: бэкенд стартует даже если Keycloak ещё не поднят.
type Verifier struct {
	discoveryURL string
	clientID     string
	http         *http.Client

	mu      sync.Mutex
	issuer  string
	jwksURI string
	keys    map[string]*rsa.PublicKey
	keysAt  time.Time
}

func NewVerifier(baseURL, realm, clientID string) *Verifier {
	return &Verifier{
		discoveryURL: baseURL + "/realms/" + realm + "/.well-known/openid-configuration",
		clientID:     clientID,
		http:         &http.Client{Timeout: 10 * time.Second},
		keys:         map[string]*rsa.PublicKey{},
	}
}

func (v *Verifier) getJSON(url string, dst any) error {
	res, err := v.http.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak: %s -> %d", url, res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(dst)
}

func (v *Verifier) discover() error {
	var disc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := v.getJSON(v.discoveryURL, &disc); err != nil {
		return err
	}
	v.issuer = disc.Issuer
	v.jwksURI = disc.JWKSURI
	return nil
}

func (v *Verifier) refreshKeys() error {
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := v.getJSON(v.jwksURI, &doc); err != nil {
		return err
	}
	keys := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}
	}
	v.keys = keys
	v.keysAt = time.Now()
	return nil
}

func (v *Verifier) keyFor(kid string) (*rsa.PublicKey, error) {
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	// Ротация ключей: не чаще раза в 30 с, иначе неизвестный kid долбит JWKS.
	if time.Since(v.keysAt) < 30*time.Second && len(v.keys) > 0 {
		return nil, errors.New("keycloak: unknown kid")
	}
	if err := v.refreshKeys(); err != nil {
		return nil, err
	}
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	return nil, errors.New("keycloak: unknown kid")
}

// Verify разбирает и проверяет подпись/issuer/срок токена и клиента (azp).
func (v *Verifier) Verify(tokenString string) (*Claims, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.issuer == "" {
		if err := v.discover(); err != nil {
			return nil, err
		}
	}
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keyFor(kid)
	},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	if claims.Azp != v.clientID {
		return nil, errors.New("keycloak: token issued for another client")
	}
	return claims, nil
}
