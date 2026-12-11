package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

type Health struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

func Handler(store *telemetry.Store) http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, http.StatusOK, Health{Status: "ok", Service: "cloudpulse-api"})
	})
	router.HandleFunc("GET /api/telemetry/health", func(w http.ResponseWriter, r *http.Request) {
		health, _ := store.Snapshot(time.Now(), 60)
		writeJSON(w, r, availabilityStatus(health), health)
	})
	router.HandleFunc("GET /api/telemetry/summary", func(w http.ResponseWriter, r *http.Request) {
		seconds, ok := summaryWindow(r.URL.RawQuery)
		if !ok {
			writeJSON(w, r, http.StatusBadRequest, apiError{Code: "invalid_window", Message: "window must be a single integer from 1 to 60"})
			return
		}
		health, summary := store.Snapshot(time.Now(), seconds)
		if status := availabilityStatus(health); status != http.StatusOK {
			writeJSON(w, r, status, apiError{Code: health.Status, Message: "Live telemetry is unavailable"})
			return
		}
		writeJSON(w, r, http.StatusOK, summary)
	})
	return router
}

func summaryWindow(rawQuery string) (int, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, false
	}
	values, present := query["window"]
	if !present {
		return 60, true
	}
	if len(values) != 1 || strings.Trim(values[0], "0123456789") != "" {
		return 0, false
	}
	seconds, err := strconv.Atoi(values[0])
	return seconds, err == nil && seconds >= 1 && seconds <= 60
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func availabilityStatus(health telemetry.Health) int {
	if health.Status == "healthy" {
		return http.StatusOK
	}
	return http.StatusServiceUnavailable
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(value)
	}
}
