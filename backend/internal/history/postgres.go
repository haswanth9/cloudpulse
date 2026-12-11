package history

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnavailable = errors.New("historical storage unavailable")

//go:embed migrations/*.sql
var migrations embed.FS

type Database struct {
	pool      *pgxpool.Pool
	retention time.Duration
	ready     atomic.Bool
}

func Open(ctx context.Context, dsn string, retention time.Duration) (*Database, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid historical database configuration")
	}
	cfg.MaxConns = 8
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("could not initialize historical database pool")
	}
	return &Database{pool: pool, retention: retention}, nil
}

func (d *Database) Close() { d.pool.Close() }

func (d *Database) Pool() *pgxpool.Pool { return d.pool }

func (d *Database) Migrate(ctx context.Context) error {
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(3972537103)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS cloudpulse_schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
			return err
		}
		entries, err := migrations.ReadDir("migrations")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			var applied bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM cloudpulse_schema_migrations WHERE version = $1)", entry.Name()).Scan(&applied); err != nil {
				return err
			}
			if applied {
				continue
			}
			sql, err := migrations.ReadFile("migrations/" + entry.Name())
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO cloudpulse_schema_migrations (version) VALUES ($1)", entry.Name()); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		d.ready.Store(true)
	}
	return err
}

func (d *Database) Maintain(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var lastCleanup time.Time
	for {
		if !d.ready.Load() {
			migration, cancel := context.WithTimeout(ctx, 4*time.Second)
			err := d.Migrate(migration)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("Telemetry database migration pending")
			}
		}
		if d.ready.Load() && time.Since(lastCleanup) >= time.Minute {
			cleanup, cancel := context.WithTimeout(ctx, 3*time.Second)
			if err := d.prune(cleanup, time.Now().Add(-d.retention)); err == nil {
				lastCleanup = time.Now()
			} else if ctx.Err() == nil {
				logger.Warn("Telemetry retention cleanup deferred")
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *Database) prune(ctx context.Context, cutoff time.Time) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM cloudpulse_measurements WHERE id IN
			(SELECT id FROM cloudpulse_measurements WHERE sampled_at < $1 ORDER BY sampled_at, id LIMIT 5000)`, cutoff); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM cloudpulse_records WHERE digest IN
			(SELECT digest FROM cloudpulse_records WHERE sampled_at < $1 ORDER BY sampled_at, digest LIMIT 5000)`, cutoff)
		return err
	})
}

func (d *Database) Ping(ctx context.Context) error {
	if !d.ready.Load() {
		return ErrUnavailable
	}
	return d.pool.Ping(ctx)
}

func (d *Database) Persist(ctx context.Context, records []telemetry.PersistRecord) error {
	if !d.ready.Load() {
		return ErrUnavailable
	}
	now := time.Now()
	cutoff := now.Add(-d.retention)
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		var service int32
		if err := tx.QueryRow(ctx, "SELECT id FROM cloudpulse_services WHERE name = $1", telemetry.Service).Scan(&service); err != nil {
			return err
		}
		rows := make([][]any, 0, len(records)*12)
		for _, record := range records {
			start := len(rows)
			var latest time.Time
			for _, p := range record.Measurements {
				if p.At.Before(cutoff) || p.At.After(now) {
					continue
				}
				latest = maxTime(latest, p.At)
				rows = append(rows, []any{service, p.At, p.Source, p.Metric, int64(p.Count), p.Sum})
			}
			if latest.IsZero() {
				continue
			}
			result, err := tx.Exec(ctx, "INSERT INTO cloudpulse_records (digest, sampled_at) VALUES ($1, $2) ON CONFLICT DO NOTHING", record.Digest[:], latest)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				rows = rows[:start]
			}
		}
		if len(rows) == 0 {
			return nil
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"cloudpulse_measurements"},
			[]string{"service_id", "sampled_at", "source", "metric", "quantity", "value_sum"}, pgx.CopyFromRows(rows))
		return err
	})
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
