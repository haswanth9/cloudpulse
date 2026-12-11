package ops

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/history"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEvaluationMissingDataAndCooldown(t *testing.T) {
	now := time.Now()
	old := now.Add(-5 * time.Second)
	hold := now.Add(-15 * time.Second)
	cooldown := now.Add(time.Minute)
	high, low := 20.0, 1.0
	rule := Rule{Config: Config{Operator: "above", Threshold: 10, Interval: 5, Sustain: 10, Cooldown: 60}, LastEvaluation: &old, PendingSince: &hold}
	if got := evaluate(rule, false, &high, now); got.action != "triggered" {
		t.Fatal(got)
	}
	if got := evaluate(rule, true, nil, now); got.action != "" || got.pending != nil {
		t.Fatal(got)
	}
	if got := evaluate(rule, true, &low, now); got.action != "resolved" || !got.cooldown.Equal(cooldown) {
		t.Fatal(got)
	}
	rule.CooldownUntil = &cooldown
	if got := evaluate(rule, false, &high, now); got.action != "" || got.pending == nil {
		t.Fatal(got)
	}
	rule.CooldownUntil = nil
	late := now.Add(-time.Minute)
	rule.LastEvaluation = &late
	if got := evaluate(rule, false, &high, now); got.action != "" || !got.pending.Equal(now) {
		t.Fatal(got)
	}
}

func TestMonitorCollectorFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	m := NewMonitor(telemetry.NewStore(false, time.Now()), nil, nil, server.URL)
	if got := m.probe(context.Background()).Components[4].Status; got != "degraded" {
		t.Fatal(got)
	}
	server.Close()
	if got := m.probe(context.Background()).Components[4].Status; got != "unavailable" {
		t.Fatal(got)
	}
	if ValidCollector("http://example.com/") || ValidCollector("http://user@localhost/") || !ValidCollector("http://collector:13133/") {
		t.Fatal("unexpected collector URL validation")
	}
}

func TestPostgresOperationsLifecycle(t *testing.T) {
	dsn := os.Getenv("CLOUDPULSE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set CLOUDPULSE_TEST_POSTGRES_URL for PostgreSQL integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("could not initialize test database pool")
	}
	defer admin.Close()
	schema := fmt.Sprintf("cloudpulse_ops_check_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	address, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid integration database URL")
	}
	query := address.Query()
	query.Set("search_path", schema)
	address.RawQuery = query.Encode()
	db, err := history.Open(ctx, address.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	store := NewStore(db.Pool())
	cfg := Config{Name: "Workload errors", Metric: "error_rate", Source: "generated", Severity: "critical", Operator: "above", Threshold: 10, Interval: 5, Sustain: 10, Cooldown: 60, Enabled: true}
	rule, err := store.SaveRule(ctx, 0, cfg)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	high, low := 20.0, 1.0
	input := map[string]*float64{"generated:error_rate": &high}
	apply := func(at time.Time, values map[string]*float64) {
		t.Helper()
		if err := store.Apply(ctx, rule.ID, at, values); err != nil {
			t.Fatal(err)
		}
	}
	alerts := func() []Alert {
		t.Helper()
		items, err := store.Alerts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	apply(now, input)
	apply(now.Add(5*time.Second), input)
	if len(alerts()) != 0 {
		t.Fatal("alert fired before sustain")
	}
	apply(now.Add(10*time.Second), input)
	apply(now.Add(15*time.Second), input)
	items := alerts()
	if len(items) != 1 || items[0].Source != "generated" {
		t.Fatal(items)
	}
	for range 2 {
		if err := store.Acknowledge(ctx, items[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	apply(now.Add(20*time.Second), nil)
	items = alerts()
	if items[0].AcknowledgedAt == nil || items[0].ResolvedAt != nil {
		t.Fatal(items)
	}
	apply(now.Add(25*time.Second), map[string]*float64{"generated:error_rate": &low})
	apply(now.Add(30*time.Second), input)
	apply(now.Add(35*time.Second), input)
	apply(now.Add(40*time.Second), input)
	if items = alerts(); len(items) != 1 || items[0].ResolvedAt == nil {
		t.Fatal(items)
	}
	page, err := store.Events(ctx, EventFilter{Source: "alerts", Hours: 24, Limit: 2}, now.Add(time.Minute))
	if err != nil || len(page.Events) != 2 || page.NextBefore == 0 {
		t.Fatal(page, err)
	}
	page, err = store.Events(ctx, EventFilter{Type: "alert_acknowledged", Search: "acknowledged", Hours: 24, Limit: 4}, now.Add(time.Minute))
	if err != nil || len(page.Events) != 1 {
		t.Fatal(page, err)
	}
}
