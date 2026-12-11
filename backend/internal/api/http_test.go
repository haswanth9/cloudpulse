package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func TestHealth(t *testing.T) {
	server := httptest.NewServer(Handler(telemetry.NewStore(false, time.Now()), nil, nil))
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "application/json" || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected health response: %s %v", response.Status, response.Header)
	}
	var body Health
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body != (Health{Status: "ok", Service: "cloudpulse-api"}) {
		t.Fatalf("unexpected health body: %+v", body)
	}
}

func TestRouting(t *testing.T) {
	for _, test := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodHead, "/api/health", http.StatusOK},
		{http.MethodPost, "/api/health", http.StatusMethodNotAllowed},
		{http.MethodGet, "/missing", http.StatusNotFound},
	} {
		response := httptest.NewRecorder()
		Handler(telemetry.NewStore(false, time.Now()), nil, nil).ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != test.status {
			t.Errorf("%s %s: got %d, want %d", test.method, test.path, response.Code, test.status)
		}
		if test.method == http.MethodHead && response.Body.Len() != 0 {
			t.Error("HEAD returned a body")
		}
	}
}

func TestTelemetryErrors(t *testing.T) {
	store := telemetry.NewStore(false, time.Now())
	for _, test := range []struct {
		path, code string
		status     int
	}{
		{"/api/telemetry/summary", "disabled", http.StatusServiceUnavailable},
		{"/api/telemetry/summary?window=0", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=1&window=60", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=abc", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=61", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?utm_source=readme", "disabled", http.StatusServiceUnavailable},
		{"/api/telemetry/summary?window=60&utm_source=readme", "disabled", http.StatusServiceUnavailable},
		{"/api/telemetry/summary?window=1&window=60&utm_source=readme", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=&utm_source=readme", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=%2B60", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=60.0", "invalid_window", http.StatusBadRequest},
		{"/api/telemetry/summary?window=%ZZ", "invalid_window", http.StatusBadRequest},
	} {
		response := httptest.NewRecorder()
		Handler(store, nil, nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		var body apiError
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil || response.Code != test.status || body.Code != test.code {
			t.Errorf("%s: got HTTP %d and %+v (%v)", test.path, response.Code, body, err)
		}
	}
}
