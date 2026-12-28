package keycloak

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrUserNotFound = errors.New("keycloak: user not found")

// Admin — клиент Admin REST API Keycloak (управление учётками realm'а).
// Авторизуется bootstrap-админом master-realm через admin-cli (password grant).
type Admin struct {
	baseURL   string
	realm     string
	adminUser string
	adminPass string
	http      *http.Client

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func NewAdmin(baseURL, realm, adminUser, adminPass string) *Admin {
	return &Admin{
		baseURL:   strings.TrimRight(baseURL, "/"),
		realm:     realm,
		adminUser: adminUser,
		adminPass: adminPass,
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

type User struct {
	ID              string              `json:"id,omitempty"`
	Username        string              `json:"username"`
	Enabled         bool                `json:"enabled"`
	CreatedTimestamp int64              `json:"createdTimestamp"`
	Attributes      map[string][]string `json:"attributes,omitempty"`
}

type Role struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *Admin) adminToken() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Now().Before(a.tokenExp) {
		return a.token, nil
	}
	form := url.Values{
		"client_id":  {"admin-cli"},
		"grant_type": {"password"},
		"username":   {a.adminUser},
		"password":   {a.adminPass},
	}
	res, err := a.http.PostForm(a.baseURL+"/realms/master/protocol/openid-connect/token", form)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", fmt.Errorf("keycloak admin token: %d (url: %s, body: %s)",
			res.StatusCode, res.Request.URL.String(), strings.TrimSpace(string(body)))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(res.Body).Decode(&tok); err != nil {
		return "", err
	}
	a.token = tok.AccessToken
	a.tokenExp = time.Now().Add(time.Duration(tok.ExpiresIn-30) * time.Second)
	return a.token, nil
}

func (a *Admin) call(method, path string, body any, dst any) error {
	token, err := a.adminToken()
	if err != nil {
		return err
	}
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.baseURL+"/admin/realms/"+a.realm+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 400 {
		return fmt.Errorf("keycloak %s %s: %d %s", method, path, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dst != nil && len(raw) > 0 {
		return json.Unmarshal(raw, dst)
	}
	return nil
}

func (a *Admin) ListUsers(search string, first, max int) ([]User, error) {
	q := url.Values{"first": {fmt.Sprint(first)}, "max": {fmt.Sprint(max)}}
	if search != "" {
		q.Set("search", search)
	}
	var users []User
	err := a.call(http.MethodGet, "/users?"+q.Encode(), nil, &users)
	return users, err
}

func (a *Admin) CountUsers() (int, error) {
	var n int
	err := a.call(http.MethodGet, "/users/count", nil, &n)
	return n, err
}

func (a *Admin) UserByID(id string) (*User, error) {
	var u User
	if err := a.call(http.MethodGet, "/users/"+url.PathEscape(id), nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (a *Admin) UserByUsername(login string) (*User, error) {
	q := url.Values{"username": {login}, "exact": {"true"}}
	var users []User
	if err := a.call(http.MethodGet, "/users?"+q.Encode(), nil, &users); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, nil
	}
	return &users[0], nil
}

func (a *Admin) CreateUser(login, password string, roles []string, attrs map[string][]string) (*User, error) {
	u := User{Username: login, Enabled: true, Attributes: attrs}
	if err := a.call(http.MethodPost, "/users", u, nil); err != nil {
		return nil, err
	}
	created, err := a.UserByUsername(login)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, fmt.Errorf("keycloak: user %s not found after create", login)
	}
	if password != "" {
		if err := a.ResetPassword(created.ID, password); err != nil {
			return nil, err
		}
	}
	if err := a.AssignRoles(created.ID, roles); err != nil {
		return nil, err
	}
	return created, nil
}

func (a *Admin) DeleteUser(id string) error {
	return a.call(http.MethodDelete, "/users/"+url.PathEscape(id), nil, nil)
}

func (a *Admin) SetEnabled(id string, enabled bool) error {
	return a.call(http.MethodPut, "/users/"+url.PathEscape(id), map[string]any{"enabled": enabled}, nil)
}

func (a *Admin) ResetPassword(id, password string) error {
	return a.call(http.MethodPut, "/users/"+url.PathEscape(id)+"/reset-password",
		map[string]any{"type": "password", "value": password, "temporary": false}, nil)
}

// SetAttributes заменяет атрибуты пользователя целиком (read-modify-write у вызывающего).
func (a *Admin) SetAttributes(id string, attrs map[string][]string) error {
	return a.call(http.MethodPut, "/users/"+url.PathEscape(id), map[string]any{"attributes": attrs}, nil)
}

func (a *Admin) RealmRole(name string) (*Role, error) {
	var r Role
	if err := a.call(http.MethodGet, "/roles/"+url.PathEscape(name), nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (a *Admin) UserRoles(id string) ([]Role, error) {
	var roles []Role
	err := a.call(http.MethodGet, "/users/"+url.PathEscape(id)+"/role-mappings/realm", nil, &roles)
	return roles, err
}

// AssignRoles добавляет realm-роли (существующие не дублируются).
func (a *Admin) AssignRoles(id string, names []string) error {
	var add []Role
	for _, name := range names {
		r, err := a.RealmRole(name)
		if err != nil {
			return err
		}
		add = append(add, *r)
	}
	return a.call(http.MethodPost, "/users/"+url.PathEscape(id)+"/role-mappings/realm", add, nil)
}

// SetRoles приводит набор realm-ролей пользователя к заданному.
func (a *Admin) SetRoles(id string, names []string) error {
	current, err := a.UserRoles(id)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var remove []Role
	for _, r := range current {
		if !want[r.Name] {
			remove = append(remove, r)
		}
	}
	if len(remove) > 0 {
		if err := a.call(http.MethodDelete, "/users/"+url.PathEscape(id)+"/role-mappings/realm", remove, nil); err != nil {
			return err
		}
	}
	return a.AssignRoles(id, names)
}

// LogoutSessions гасит активные сессии пользователя (немедленный отзыв доступа).
func (a *Admin) LogoutSessions(id string) error {
	return a.call(http.MethodPost, "/users/"+url.PathEscape(id)+"/logout", nil, nil)
}

// EnsureUser создаёт учётку при отсутствии и гарантирует роли; пароль не трогает,
// если учётка уже существует (идемпотентный bootstrap главного админа).
func (a *Admin) EnsureUser(login, password string, roles []string) (*User, error) {
	u, err := a.UserByUsername(login)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return a.CreateUser(login, password, roles, nil)
	}
	if err := a.SetRoles(u.ID, roles); err != nil {
		return nil, err
	}
	return u, nil
}
