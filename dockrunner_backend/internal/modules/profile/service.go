package profile

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"dockrunner_backend/pkg/keycloak"
)

// Profile — данные учётки Keycloak, нужные бэкенду вне access-токена.
type Profile struct {
	Enabled     bool
	Plan        string
	PlanExpires string
}

const cacheTTL = 60 * time.Second

type entry struct {
	profile Profile
	at      time.Time
}

// Service кеширует атрибуты учёток Keycloak (план, блокировка), чтобы не
// ходить в Admin API на каждый запрос. Ошибка Keycloak не роняет запросы:
// вызывающие решают сами (middleware — fail-open, квоты — fallback student).
type Service struct {
	admin  *keycloak.Admin
	logger *zap.Logger
	mu     sync.Mutex
	cache  map[string]entry
}

func NewService(admin *keycloak.Admin, logger *zap.Logger) *Service {
	return &Service{admin: admin, logger: logger, cache: map[string]entry{}}
}

func (s *Service) Get(ctx context.Context, login string) (Profile, error) {
	s.mu.Lock()
	e, ok := s.cache[login]
	s.mu.Unlock()
	if ok && time.Since(e.at) < cacheTTL {
		return e.profile, nil
	}
	u, err := s.admin.UserByUsername(login)
	if err != nil {
		return Profile{}, err
	}
	if u == nil {
		return Profile{}, keycloak.ErrUserNotFound
	}
	p := Profile{Enabled: u.Enabled, Plan: "student"}
	if v := u.Attributes["plan"]; len(v) > 0 && v[0] != "" {
		p.Plan = v[0]
	}
	if v := u.Attributes["planExpires"]; len(v) > 0 {
		p.PlanExpires = v[0]
	}
	s.mu.Lock()
	s.cache[login] = entry{profile: p, at: time.Now()}
	s.mu.Unlock()
	return p, nil
}

// Plan — план пользователя с fallback student (как было при чтении users.plan_id).
func (s *Service) Plan(ctx context.Context, login string) string {
	p, err := s.Get(ctx, login)
	if err != nil || p.Plan == "" {
		return "student"
	}
	return p.Plan
}

// Invalidate сбрасывает кеш после админских изменений (блок/план/роли).
func (s *Service) Invalidate(login string) {
	s.mu.Lock()
	delete(s.cache, login)
	s.mu.Unlock()
}
