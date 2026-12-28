package users

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"dockrunner_backend/internal/modules/profile"
	"dockrunner_backend/pkg/keycloak"
)

// ErrForbidden — обычный админ трогает админа: нужен главный (суперпользователь).
var ErrForbidden = errors.New("только главный администратор может управлять администраторами")

var ErrUserExists = errors.New("user already exists")

// Cleaner сносит ресурсы пользователя вне Keycloak: контейнеры/тома/папки
// на воркерах, учётки managed-БД, сессии. Вызывается до каскада в БД.
type Cleaner interface {
	CleanupUser(ctx context.Context, userID, login string) error
}

// User — представление учётки Keycloak для панели (JSON-контракт прежний).
type User struct {
	ID          string     `json:"id"`
	Login       string     `json:"login"`
	Role        string     `json:"role"`
	Blocked     bool       `json:"blocked"`
	IsSuperuser bool       `json:"is_superuser"`
	PlanID      string     `json:"plan_id"`
	PlanExpires *time.Time `json:"plan_expires"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Service struct {
	repo     *Repository
	kc       *keycloak.Admin
	profiles *profile.Service
	logger   *zap.Logger
	cleaner  Cleaner
}

func NewService(repo *Repository, kc *keycloak.Admin, profiles *profile.Service, logger *zap.Logger) *Service {
	return &Service{repo: repo, kc: kc, profiles: profiles, logger: logger}
}

// SetCleaner подключает зачистку ресурсов (собирается в роутере, где доступны
// containers/integrations). Без cleaner удаление ограничивается каскадом БД.
func (s *Service) SetCleaner(c Cleaner) { s.cleaner = c }

func (s *Service) view(u *keycloak.User) (*User, error) {
	roles, err := s.kc.UserRoles(u.ID)
	if err != nil {
		return nil, err
	}
	out := &User{
		ID:        u.ID,
		Login:     u.Username,
		Blocked:   !u.Enabled,
		PlanID:    "student",
		CreatedAt: time.UnixMilli(u.CreatedTimestamp).UTC(),
	}
	for _, r := range roles {
		switch r.Name {
		case "superuser":
			out.IsSuperuser = true
			out.Role = "admin"
		case "admin":
			out.Role = "admin"
		}
	}
	if out.Role == "" {
		out.Role = "user"
	}
	if v := u.Attributes["plan"]; len(v) > 0 && v[0] != "" {
		out.PlanID = v[0]
	}
	if v := u.Attributes["planExpires"]; len(v) > 0 && v[0] != "" {
		if t, err := time.Parse(time.RFC3339, v[0]); err == nil {
			out.PlanExpires = &t
		} else if t, err := time.Parse("2006-01-02", v[0]); err == nil {
			utc := t.UTC()
			out.PlanExpires = &utc
		}
	}
	return out, nil
}

func (s *Service) List(ctx context.Context, page, limit int) ([]User, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}
	raw, err := s.kc.ListUsers("", (page-1)*limit, limit)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.kc.CountUsers()
	if err != nil {
		return nil, 0, err
	}
	users := make([]User, 0, len(raw))
	for i := range raw {
		u, err := s.view(&raw[i])
		if err != nil {
			return nil, 0, err
		}
		users = append(users, *u)
	}
	return users, int64(total), nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*User, error) {
	u, err := s.kc.UserByID(id)
	if err != nil {
		return nil, err
	}
	return s.view(u)
}

// checkManage проверяет, может ли requester управлять target:
// админами (и суперадмином) управляет только главный.
func checkManage(requesterLogin string, requesterSuperuser bool, target *User) error {
	if target.IsSuperuser && requesterLogin != target.Login {
		return ErrForbidden
	}
	if target.Role == "admin" && !requesterSuperuser {
		return ErrForbidden
	}
	return nil
}

func (s *Service) UpdateRole(ctx context.Context, actorLogin string, actorSuperuser bool, id, role string) error {
	target, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkManage(actorLogin, actorSuperuser, target); err != nil {
		return err
	}
	if role == "admin" && !actorSuperuser {
		return ErrForbidden
	}
	names := []string{"user"}
	if role == "admin" {
		names = []string{"admin"}
		if target.IsSuperuser {
			names = append(names, "superuser")
		}
	}
	if err := s.kc.SetRoles(id, names); err != nil {
		return err
	}
	s.profiles.Invalidate(target.Login)
	return nil
}

func (s *Service) SetBlocked(ctx context.Context, actorLogin string, actorSuperuser bool, id string, blocked bool) error {
	target, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	// Главного не блокирует никто, даже он сам.
	if target.IsSuperuser {
		return ErrForbidden
	}
	if err := checkManage(actorLogin, actorSuperuser, target); err != nil {
		return err
	}
	if err := s.kc.SetEnabled(id, !blocked); err != nil {
		return err
	}
	if blocked {
		// Гасим активные сессии, чтобы блокировка действовала сразу.
		if err := s.kc.LogoutSessions(id); err != nil {
			s.logger.Warn("logout sessions failed", zap.String("login", target.Login), zap.Error(err))
		}
	}
	s.profiles.Invalidate(target.Login)
	return nil
}

func (s *Service) SetPassword(ctx context.Context, actorLogin string, actorSuperuser bool, id, password string) error {
	if len(password) < 6 || len(password) > 72 {
		return errors.New("password must be 6..72 chars")
	}
	target, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := checkManage(actorLogin, actorSuperuser, target); err != nil {
		return err
	}
	return s.kc.ResetPassword(id, password)
}

func (s *Service) SetPlan(ctx context.Context, id, planID string, expires *time.Time) error {
	u, err := s.kc.UserByID(id)
	if err != nil {
		return err
	}
	attrs := u.Attributes
	if attrs == nil {
		attrs = map[string][]string{}
	}
	attrs["plan"] = []string{planID}
	if expires != nil {
		attrs["planExpires"] = []string{expires.UTC().Format(time.RFC3339)}
	} else {
		delete(attrs, "planExpires")
	}
	if err := s.kc.SetAttributes(id, attrs); err != nil {
		return err
	}
	s.profiles.Invalidate(u.Username)
	return nil
}

func (s *Service) AdminCreate(ctx context.Context, login, password, role, planID string) (*User, error) {
	if u, _ := s.kc.UserByUsername(login); u != nil {
		return nil, ErrUserExists
	}
	names := []string{"user"}
	if role == "admin" {
		names = []string{"admin"}
	}
	attrs := map[string][]string{"plan": {planID}}
	u, err := s.kc.CreateUser(login, password, names, attrs)
	if err != nil {
		return nil, err
	}
	return s.view(u)
}

func (s *Service) Delete(ctx context.Context, actorLogin string, actorSuperuser bool, id string) error {
	target, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if target.IsSuperuser {
		return ErrForbidden
	}
	if err := checkManage(actorLogin, actorSuperuser, target); err != nil {
		return err
	}
	if s.cleaner != nil {
		if err := s.cleaner.CleanupUser(ctx, target.ID, target.Login); err != nil {
			return err
		}
	}
	if err := s.repo.DeleteUserData(ctx, target.Login); err != nil {
		return err
	}
	if err := s.kc.DeleteUser(id); err != nil {
		return err
	}
	s.profiles.Invalidate(target.Login)
	return nil
}
