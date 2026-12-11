package ops

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/history"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

type Component struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Snapshot struct {
	CheckedAt  time.Time          `json:"checkedAt"`
	Components []Component        `json:"components"`
	Pipeline   telemetry.Health   `json:"pipeline"`
	Cache      history.CacheStats `json:"cache"`
}

type Monitor struct {
	metrics   *telemetry.Store
	db        *history.Database
	cache     *history.Cache
	collector string
	client    *http.Client
	mu        sync.RWMutex
	last      Snapshot
}

func NewMonitor(metrics *telemetry.Store, db *history.Database, cache *history.Cache, collector string) *Monitor {
	return &Monitor{metrics: metrics, db: db, cache: cache, collector: collector, client: &http.Client{
		Timeout:       900 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func ValidCollector(value string) bool {
	if value == "" {
		return true
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "http" && u.User == nil && u.RawQuery == "" && !u.ForceQuery &&
		u.Fragment == "" && (u.Hostname() == "collector" || u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost") &&
		(u.Path == "" || u.Path == "/")
}

func (m *Monitor) Read() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.last.Components == nil || time.Since(m.last.CheckedAt) > 15*time.Second {
		return Snapshot{CheckedAt: m.last.CheckedAt, Components: components(), Cache: history.CacheStats{Status: "unknown"}}
	}
	return m.last
}

func components() []Component {
	return []Component{
		{"api", "Go API", "healthy", "HTTP process is serving requests"},
		{"postgres", "PostgreSQL", "unknown", "Database readiness has not been measured"},
		{"redis", "Redis", "unknown", "Cache connectivity has not been measured"},
		{"kafka", "Kafka", "unknown", "Broker connectivity has not been measured"},
		{"collector", "OpenTelemetry Collector", "unknown", "Collector health has not been measured"},
		{"pipeline", "Telemetry pipeline", "unknown", "Freshness has not been measured"},
	}
}

func (m *Monitor) probe(ctx context.Context) Snapshot {
	now := time.Now().UTC()
	pipeline, _ := m.metrics.Snapshot(now, 60)
	result := Snapshot{CheckedAt: now, Components: components(), Pipeline: pipeline, Cache: history.CacheStats{Status: "disabled"}}
	var wg sync.WaitGroup
	wg.Go(func() {
		if m.db == nil {
			return
		}
		state := &result.Components[1]
		probe, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		state.Status, state.Detail = "unavailable", "Database readiness check failed"
		if m.db.Ping(probe) == nil {
			state.Status, state.Detail = "healthy", "Database is reachable and migrations are ready"
		}
	})
	wg.Go(func() {
		if m.cache == nil {
			return
		}
		result.Cache = m.cache.Health(ctx)
		state := &result.Components[2]
		if result.Cache.Status == "healthy" {
			state.Status, state.Detail = "healthy", "Cache is reachable"
		} else if result.Cache.Status == "unavailable" {
			state.Status, state.Detail = "unavailable", "Cache probe failed; queries can bypass Redis"
		}
	})
	wg.Go(func() {
		if m.collector == "" {
			return
		}
		state := &result.Components[4]
		state.Status, state.Detail = "unavailable", "Collector health endpoint is unreachable"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.collector, nil)
		if err != nil {
			return
		}
		response, err := m.client.Do(req)
		if err != nil {
			return
		}
		_ = response.Body.Close()
		if response.StatusCode == http.StatusOK {
			state.Status, state.Detail = "healthy", "Collector health endpoint responded"
		} else {
			state.Status, state.Detail = "degraded", "Collector reported an unhealthy status"
		}
	})
	if pipeline.KafkaConnected {
		result.Components[3].Status, result.Components[3].Detail = "healthy", "Consumer broker probe succeeded"
	} else if pipeline.Status != "disabled" && pipeline.Status != "starting" {
		result.Components[3].Status, result.Components[3].Detail = "unavailable", "Consumer broker probe did not succeed"
	}
	switch pipeline.Status {
	case "healthy":
		result.Components[5].Status, result.Components[5].Detail = "healthy", "Fresh telemetry is reaching the API"
	case "starting":
		result.Components[5].Status, result.Components[5].Detail = "degraded", "Waiting for the first measured samples"
	case "disconnected":
		result.Components[5].Status, result.Components[5].Detail = "unavailable", "The consumer has no fresh telemetry"
	}
	wg.Wait()
	m.mu.Lock()
	m.last = result
	m.mu.Unlock()
	return result
}

func measurements(health Snapshot, summary telemetry.Summary, ready bool) map[string]*float64 {
	values := make(map[string]*float64, 10)
	if ready {
		for _, source := range []struct {
			name    string
			traffic telemetry.Traffic
		}{{"local", summary.Local}, {"generated", summary.Generated}} {
			if source.traffic.Requests == 0 {
				continue
			}
			rate := float64(source.traffic.Requests) / float64(summary.WindowSeconds)
			values[source.name+":throughput"] = &rate
			values[source.name+":error_rate"] = source.traffic.ErrorRatePercent
			values[source.name+":latency"] = source.traffic.MeanLatencyMs
		}
	}
	for _, c := range health.Components {
		if c.Status == "unknown" {
			continue
		}
		value := 0.0
		if c.Status == "healthy" {
			value = 1
		}
		values["system:"+c.ID] = &value
	}
	return values
}

func (m *Monitor) Run(ctx context.Context, store *Store, retention time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	previous := map[string]string{}
	var rejected uint64
	var pending []Event
	var lastPrune time.Time
	var lastWarn time.Time
	for ctx.Err() == nil {
		snapshot := m.probe(ctx)
		for _, c := range snapshot.Components {
			if before, known := previous[c.ID]; known && before != c.Status {
				severity := "info"
				if c.Status != "healthy" {
					severity = "warning"
				}
				pending = append(pending, Event{At: snapshot.CheckedAt, Severity: severity, Source: c.ID, Type: "health_changed", Message: c.Name + " health changed", Detail: map[string]any{"previous": before, "current": c.Status}})
			}
			previous[c.ID] = c.Status
		}
		if count := snapshot.Pipeline.RejectedRecords; count > rejected {
			pending = append(pending, Event{At: snapshot.CheckedAt, Severity: "warning", Source: "pipeline", Type: "records_rejected", Message: "Unsupported or malformed telemetry records rejected", Detail: map[string]any{"count": count - rejected}})
			rejected = count
		}
		if len(pending) > 64 {
			pending = append([]Event(nil), pending[len(pending)-64:]...)
		}
		if store != nil {
			tick, cancel := context.WithTimeout(ctx, 3*time.Second)
			if len(pending) > 0 && store.RecordEvents(tick, pending) == nil {
				pending = nil
			}
			rules, err := store.Rules(tick)
			if err == nil {
				health, summary := m.metrics.Snapshot(time.Now(), 60)
				values := measurements(snapshot, summary, health.Status == "healthy")
				for _, r := range rules {
					if !r.Enabled || (r.LastEvaluation != nil && snapshot.CheckedAt.Sub(*r.LastEvaluation) < time.Duration(r.Interval)*time.Second) {
						continue
					}
					if err = store.Apply(tick, r.ID, snapshot.CheckedAt, values); err != nil {
						break
					}
				}
			}
			if err == nil && time.Since(lastPrune) > time.Minute {
				if store.Prune(tick, time.Now().Add(-retention)) == nil {
					lastPrune = time.Now()
				}
			}
			if err != nil && ctx.Err() == nil && time.Since(lastWarn) > 30*time.Second {
				logger.Warn("Operations storage unavailable; evaluation will retry")
				lastWarn = time.Now()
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
