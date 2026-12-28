package overview

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DailyPoint — среднесуточная загрузка CPU/RAM кластера (проценты).
// Формат дня DD.MM совместим с прежним графиком из VictoriaMetrics.
type DailyPoint struct {
	Day string  `json:"day"`
	CPU float64 `json:"cpu"`
	RAM float64 `json:"ram"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// QueryClusterDaily отдаёт среднесуточные CPU/RAM из агрегатов heartbeat'ов
// (cluster_metrics_daily наполняется модулем agents).
func (r *Repository) QueryClusterDaily(ctx context.Context, days int) ([]DailyPoint, error) {
	if days <= 0 || days > 90 {
		days = 14
	}
	rows, err := r.pool.Query(ctx, `
		SELECT to_char(day, 'DD.MM'), cpu_sum / samples, ram_sum / samples
		FROM cluster_metrics_daily
		WHERE day >= CURRENT_DATE - ($1::int) AND samples > 0
		ORDER BY day`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []DailyPoint{}
	for rows.Next() {
		var p DailyPoint
		if err := rows.Scan(&p.Day, &p.CPU, &p.RAM); err != nil {
			return nil, err
		}
		p.CPU = float64(int(p.CPU*100+0.5)) / 100
		p.RAM = float64(int(p.RAM*100+0.5)) / 100
		points = append(points, p)
	}
	return points, rows.Err()
}