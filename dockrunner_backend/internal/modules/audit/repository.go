package audit

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// Event — запись аудита: кто, когда, откуда и что сделал.
type Event struct {
	ID         uuid.UUID `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	ActorLogin string    `json:"actor_login"`
	ActorIP    string    `json:"actor_ip"`
	UserAgent  string    `json:"user_agent"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Details    string    `json:"details"`
	Success    bool      `json:"success"`
}

type Repository struct {
	pool   *pgxpool.Pool
	logger *zap.Logger
}

func NewRepository(pool *pgxpool.Pool, logger *zap.Logger) *Repository {
	return &Repository{pool: pool, logger: logger}
}

func (r *Repository) Insert(ctx context.Context, e Event) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO audit_events (id, actor_login, actor_ip, user_agent, action, target_type, target_id, details, success)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ID, e.ActorLogin, e.ActorIP, e.UserAgent, e.Action, e.TargetType, e.TargetID, e.Details, e.Success)
	return err
}

func scanEvent(row pgx.Row) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.CreatedAt, &e.ActorLogin, &e.ActorIP, &e.UserAgent, &e.Action, &e.TargetType, &e.TargetID, &e.Details, &e.Success)
	return e, err
}

const eventColumns = `id, created_at, actor_login, actor_ip, user_agent, action, target_type, target_id, details, success`

func (r *Repository) List(ctx context.Context, actor string, limit, offset int) ([]Event, int64, error) {
	var rows pgx.Rows
	var total int64
	var err error
	if actor == "" {
		rows, err = r.pool.Query(ctx, `SELECT `+eventColumns+` FROM audit_events ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
		if err != nil {
			return nil, 0, err
		}
		err = r.pool.QueryRow(ctx, `SELECT count(*) FROM audit_events`).Scan(&total)
	} else {
		rows, err = r.pool.Query(ctx, `SELECT `+eventColumns+` FROM audit_events WHERE actor_login = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, actor, limit, offset)
		if err != nil {
			return nil, 0, err
		}
		err = r.pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE actor_login = $1`, actor).Scan(&total)
	}
	if err != nil {
		rows.Close()
		return nil, 0, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, 0, err
		}
		events = append(events, e)
	}
	return events, total, rows.Err()
}

func (r *Repository) DeleteOlder(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM audit_events WHERE created_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}