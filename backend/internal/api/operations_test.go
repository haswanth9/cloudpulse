package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/ops"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func TestOperationValidation(t *testing.T) {
	f, ok := operationFilter("severity=warning&source=redis&type=health_changed&before=100&hours=1&limit=20&q=health")
	if !ok || f.Before != 100 || f.Search != "health" {
		t.Fatal(f, ok)
	}
	for _, input := range []string{"severity=fake", "type=made_up", "hours=169", "limit=51", "before=-1", "source=redis&source=kafka", "q=%ZZ"} {
		if _, ok := operationFilter(input); ok {
			t.Fatalf("accepted %s", input)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"unknown":1}`))
	request.Header.Set("Content-Type", "application/json")
	if decodeOperation(httptest.NewRecorder(), request, &ops.Config{}) {
		t.Fatal("unknown field accepted")
	}
	metrics := telemetry.NewStore(false, time.Now())
	router := Handler(metrics, nil, nil)
	RegisterOperations(router, ops.NewMonitor(metrics, nil, nil, ""), nil, metrics)
	for _, test := range []struct {
		path   string
		status int
	}{
		{"/api/operations/health", 200}, {"/api/operations/services/cloudpulse-api", 200},
		{"/api/operations/services/invented", 404}, {"/api/operations/events", 503}, {"/api/health", 200},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.status {
			t.Errorf("%s: got %d want %d", test.path, response.Code, test.status)
		}
	}
}
