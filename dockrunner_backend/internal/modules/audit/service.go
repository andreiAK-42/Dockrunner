package audit

import (
	"context"
	"time"

	"go.uber.org/zap"
)

type Service struct {
	repo   *Repository
	logger *zap.Logger
}

func NewService(repo *Repository, logger *zap.Logger) *Service {
	return &Service{repo: repo, logger: logger}
}

// Record пишет событие асинхронно: аудит не должен тормозить запросы и тем
// более ронять их при недоступной БД. Контекст запроса не используется —
// он отменяется сразу после ответа.
func (s *Service) Record(e Event) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.repo.Insert(ctx, e); err != nil {
			s.logger.Warn("audit record failed", zap.String("action", e.Action), zap.Error(err))
		}
	}()
}

func (s *Service) List(ctx context.Context, actor string, page, limit int) ([]Event, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if page <= 0 {
		page = 1
	}
	return s.repo.List(ctx, actor, limit, (page-1)*limit)
}

// StartCleanup удаляет записи старше retention раз в сутки.
func (s *Service) StartCleanup(ctx context.Context, retentionDays int) {
	if retentionDays <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cutoff := time.Now().AddDate(0, 0, -retentionDays)
				n, err := s.repo.DeleteOlder(ctx, cutoff)
				if err != nil {
					s.logger.Warn("audit cleanup failed", zap.Error(err))
				} else if n > 0 {
					s.logger.Info("audit cleanup", zap.Int64("removed", n))
				}
			}
		}
	}()
}