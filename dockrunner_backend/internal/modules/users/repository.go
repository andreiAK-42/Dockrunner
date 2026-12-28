package users

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// Repository хранит только каскад данных пользователя в Postgres.
// Сама учётка живёт в Keycloak; остальные таблицы завязаны на owner_login.
type Repository struct {
	pool   *pgxpool.Pool
	logger *zap.Logger
}

func NewRepository(pool *pgxpool.Pool, logger *zap.Logger) *Repository {
	return &Repository{pool: pool, logger: logger}
}

// DeleteUserData удаляет все записи пользователя в БД одной транзакцией.
// Ресурсы на воркерах (контейнеры, тома, папки) сносятся отдельно через Cleaner,
// учётка — в Keycloak вызывающим сервисом.
func (r *Repository) DeleteUserData(ctx context.Context, login string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sql := range []string{
		`DELETE FROM containers WHERE owner_login = $1`,
		`DELETE FROM volumes WHERE owner_login = $1`,
		`DELETE FROM env_configs WHERE owner_login = $1`,
		`DELETE FROM launch_requests WHERE owner_login = $1`,
		`DELETE FROM balance_transactions WHERE owner_login = $1`,
		`DELETE FROM database_users WHERE owner_login = $1`,
		`DELETE FROM storage_usage WHERE owner_login = $1`,
		`DELETE FROM balances WHERE owner_login = $1`,
	} {
		if _, err := tx.Exec(ctx, sql, login); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
