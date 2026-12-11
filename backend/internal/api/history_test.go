package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func TestHistoryQueryValidation(t *testing.T) {
	now := time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC)
	valid := "service=cloudpulse-api&interval=5m&from=2026-01-01T12:00:00Z&to=2026-01-01T15:00:00Z"
	query, ok := historyQuery(valid, now)
	if !ok || query.IntervalSeconds != 300 || query.To.Sub(query.From) != 3*time.Hour {
		t.Fatal(query, ok)
	}
	for _, raw := range []string{
		valid + "&service=other",
		"service=cloudpulse-api&interval=1m&from=2026-01-01T09:00:00Z&to=2026-01-01T15:00:00Z",
		"service=injected%27&interval=5m&from=2026-01-01T12:00:00Z&to=2026-01-01T15:00:00Z",
		"service=cloudpulse-api&interval=5m&from=2026-01-01T15:00:00Z&to=2026-01-01T12:00:00Z",
		"service=cloudpulse-api&interval=5m&from=2026-01-01T12:00:00.1Z&to=2026-01-01T15:00:00Z",
		"service=cloudpulse-api&interval=5m&from=2026-01-01T12:00:00Z&to=2026-01-01T16:00:00Z",
	} {
		if _, ok := historyQuery(raw, now); ok {
			t.Errorf("invalid query accepted: %s", raw)
		}
	}
	handler := Handler(telemetry.NewStore(false, now), nil, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/telemetry/history?"+valid, nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatal(response.Code)
	}
}
