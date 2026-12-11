package ops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const ruleColumns = "id,name,metric,source,severity,operator,threshold,interval_seconds,sustain_seconds,cooldown_seconds,enabled,last_evaluation,pending_since,cooldown_until"
const alertColumns = "id,rule_id,rule_name,metric,source,severity,observed,opened_at,acknowledged_at,resolved_at,resolution"

func scanRule(row pgx.Row) (Rule, error) {
	var r Rule
	err := row.Scan(&r.ID, &r.Name, &r.Metric, &r.Source, &r.Severity, &r.Operator, &r.Threshold, &r.Interval, &r.Sustain, &r.Cooldown, &r.Enabled, &r.LastEvaluation, &r.PendingSince, &r.CooldownUntil)
	return r, err
}

func (s *Store) Rules(ctx context.Context) ([]Rule, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+ruleColumns+" FROM cloudpulse_alert_rules ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Rule, error) { return scanRule(row) })
}

func (s *Store) Alerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+alertColumns+" FROM cloudpulse_alerts ORDER BY (resolved_at IS NULL) DESC,id DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Alert, error) {
		var a Alert
		err := row.Scan(&a.ID, &a.RuleID, &a.Name, &a.Metric, &a.Source, &a.Severity, &a.Observed, &a.OpenedAt, &a.AcknowledgedAt, &a.ResolvedAt, &a.Resolution)
		return a, err
	})
}

func (s *Store) SaveRule(ctx context.Context, id int64, c Config) (Rule, error) {
	if !c.Valid() {
		return Rule{}, ErrInvalid
	}
	var result Rule
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if id == 0 {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(3972537104)"); err != nil {
				return err
			}
			var count int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM cloudpulse_alert_rules").Scan(&count); err != nil {
				return err
			}
			if count >= 50 {
				return ErrLimit
			}
			result, err = scanRule(tx.QueryRow(ctx, `INSERT INTO cloudpulse_alert_rules
				(name,metric,source,severity,operator,threshold,interval_seconds,sustain_seconds,cooldown_seconds,enabled)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+ruleColumns, c.Name, c.Metric, c.Source, c.Severity, c.Operator, c.Threshold, c.Interval, c.Sustain, c.Cooldown, c.Enabled))
		} else {
			old, lookup := scanRule(tx.QueryRow(ctx, "SELECT "+ruleColumns+" FROM cloudpulse_alert_rules WHERE id=$1 FOR UPDATE", id))
			if lookup != nil {
				return lookup
			}
			if old.Config == c {
				result = old
				return nil
			}
			result, err = scanRule(tx.QueryRow(ctx, `UPDATE cloudpulse_alert_rules SET name=$1,metric=$2,source=$3,severity=$4,operator=$5,
				threshold=$6,interval_seconds=$7,sustain_seconds=$8,cooldown_seconds=$9,enabled=$10,
				last_evaluation=NULL,pending_since=NULL,cooldown_until=NULL WHERE id=$11 RETURNING `+ruleColumns, c.Name, c.Metric, c.Source, c.Severity, c.Operator, c.Threshold, c.Interval, c.Sustain, c.Cooldown, c.Enabled, id))
			if err == nil {
				reason := "rule_changed"
				if !c.Enabled {
					reason = "rule_disabled"
				}
				err = resolve(ctx, tx, id, time.Now(), reason)
			}
		}
		if err != nil {
			return err
		}
		return appendEvent(ctx, tx, Event{At: time.Now(), Severity: "info", Source: "alerts", Type: "rule_saved", Message: "Alert rule saved", Detail: map[string]any{"ruleId": result.ID, "enabled": c.Enabled}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrMissing
	}
	return result, err
}

func (s *Store) Acknowledge(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var acknowledged, resolved *time.Time
		if err := tx.QueryRow(ctx, "SELECT acknowledged_at,resolved_at FROM cloudpulse_alerts WHERE id=$1 FOR UPDATE", id).Scan(&acknowledged, &resolved); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrMissing
			}
			return err
		}
		if acknowledged != nil {
			return nil
		}
		if resolved != nil {
			return ErrInvalid
		}
		now := time.Now()
		if _, err := tx.Exec(ctx, "UPDATE cloudpulse_alerts SET acknowledged_at=$2 WHERE id=$1", id, now); err != nil {
			return err
		}
		return appendEvent(ctx, tx, Event{At: now, Severity: "info", Source: "alerts", Type: "alert_acknowledged", Message: "Alert acknowledged", Detail: map[string]any{"alertId": id}})
	})
}

func (s *Store) Apply(ctx context.Context, id int64, now time.Time, values map[string]*float64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := scanRule(tx.QueryRow(ctx, "SELECT "+ruleColumns+" FROM cloudpulse_alert_rules WHERE id=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		if !r.Enabled || (r.LastEvaluation != nil && now.Sub(*r.LastEvaluation) < time.Duration(r.Interval)*time.Second) {
			return nil
		}
		var open bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM cloudpulse_alerts WHERE rule_id=$1 AND resolved_at IS NULL)", id).Scan(&open); err != nil {
			return err
		}
		value := values[r.Source+":"+r.Metric]
		d := evaluate(r, open, value, now)
		if _, err := tx.Exec(ctx, "UPDATE cloudpulse_alert_rules SET last_evaluation=$2,pending_since=$3,cooldown_until=$4 WHERE id=$1", id, now, d.pending, d.cooldown); err != nil {
			return err
		}
		switch d.action {
		case "triggered":
			var alertID int64
			err := tx.QueryRow(ctx, `INSERT INTO cloudpulse_alerts(rule_id,rule_name,metric,source,severity,observed,opened_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, id, r.Name, r.Metric, r.Source, r.Severity, *value, now).Scan(&alertID)
			if err != nil {
				return err
			}
			return appendEvent(ctx, tx, Event{At: now, Severity: r.Severity, Source: "alerts", Type: "alert_triggered", Message: "Alert threshold triggered", Detail: map[string]any{"alertId": alertID, "trafficSource": r.Source, "observed": *value}})
		case "resolved":
			return resolve(ctx, tx, id, now, "threshold_recovered")
		}
		return nil
	})
}

func resolve(ctx context.Context, tx pgx.Tx, ruleID int64, now time.Time, reason string) error {
	var alertID int64
	err := tx.QueryRow(ctx, "UPDATE cloudpulse_alerts SET resolved_at=$2,resolution=$3 WHERE rule_id=$1 AND resolved_at IS NULL RETURNING id", ruleID, now, reason).Scan(&alertID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return appendEvent(ctx, tx, Event{At: now, Severity: "info", Source: "alerts", Type: "alert_resolved", Message: "Alert resolved", Detail: map[string]any{"alertId": alertID, "reason": reason}})
}

func appendEvent(ctx context.Context, tx pgx.Tx, event Event) error {
	_, err := tx.Exec(ctx, `INSERT INTO cloudpulse_operational_events(occurred_at,severity,source,event_type,message,detail)
		VALUES ($1,$2,$3,$4,$5,$6)`, event.At, event.Severity, event.Source, event.Type, event.Message, event.Detail)
	return err
}

func (s *Store) RecordEvents(ctx context.Context, events []Event) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, event := range events {
			if err := appendEvent(ctx, tx, event); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Events(ctx context.Context, f EventFilter, now time.Time) (EventPage, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,occurred_at,severity,source,event_type,message,detail FROM cloudpulse_operational_events
		WHERE occurred_at >= $1 AND ($2='' OR severity=$2) AND ($3='' OR source=$3) AND ($4='' OR event_type=$4)
		AND ($5='' OR strpos(lower(message),lower($5))>0) AND ($6::bigint=0 OR id<$6) ORDER BY id DESC LIMIT $7`,
		now.Add(-time.Duration(f.Hours)*time.Hour), f.Severity, f.Source, f.Type, f.Search, f.Before, f.Limit+1)
	if err != nil {
		return EventPage{}, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.ID, &e.At, &e.Severity, &e.Source, &e.Type, &e.Message, &e.Detail)
		return e, err
	})
	if err != nil {
		return EventPage{}, err
	}
	result := EventPage{Events: events}
	if len(events) > f.Limit {
		result.Events = events[:f.Limit]
		result.NextBefore = result.Events[len(result.Events)-1].ID
	}
	return result, nil
}

func (s *Store) Prune(ctx context.Context, cutoff time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM cloudpulse_operational_events WHERE id IN
			(SELECT id FROM cloudpulse_operational_events WHERE occurred_at < $1 ORDER BY occurred_at LIMIT 1000)`, cutoff); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cloudpulse_operational_events WHERE id IN
			(SELECT id FROM cloudpulse_operational_events ORDER BY id DESC OFFSET 10000 LIMIT 1000)`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM cloudpulse_alerts WHERE id IN
			(SELECT id FROM cloudpulse_alerts WHERE resolved_at < $1 ORDER BY resolved_at LIMIT 1000)`, cutoff)
		return err
	})
}
