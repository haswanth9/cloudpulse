package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/history"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func registerHistory(router *http.ServeMux, db *history.Database, cache *history.Cache) {
	router.HandleFunc("GET /api/telemetry/storage/health", func(w http.ResponseWriter, r *http.Request) {
		status, statusCode := "disabled", http.StatusServiceUnavailable
		if db != nil {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			err := db.Ping(ctx)
			cancel()
			status = "unavailable"
			if err == nil {
				status, statusCode = "healthy", http.StatusOK
			}
		}
		stats := history.CacheStats{Status: "disabled"}
		if cache != nil {
			stats = cache.Health(r.Context())
		}
		writeJSON(w, r, statusCode, struct {
			PostgreSQL string             `json:"postgresql"`
			Redis      history.CacheStats `json:"redis"`
		}{status, stats})
	})
	router.HandleFunc("GET /api/telemetry/history", func(w http.ResponseWriter, r *http.Request) {
		query, ok := historyQuery(r.URL.RawQuery, time.Now())
		if !ok {
			writeJSON(w, r, http.StatusBadRequest, apiError{Code: "invalid_history_query", Message: "Provide from and to as RFC3339 timestamps, service cloudpulse-api, and interval 1m, 5m or 15m. The range must fit within 24 hours and 240 buckets."})
			return
		}
		if db == nil {
			writeJSON(w, r, http.StatusServiceUnavailable, apiError{Code: "history_disabled", Message: "Historical storage is disabled"})
			return
		}
		key := fmt.Sprintf("cloudpulse:v1:history:%s:%d:%d:%d", query.Service, query.From.Unix(), query.To.Unix(), query.IntervalSeconds)
		cacheResult := "BYPASS"
		var result history.Result
		if cache != nil {
			cacheResult = cache.Get(r.Context(), key, &result)
		}
		w.Header().Set("X-CloudPulse-Cache", cacheResult)
		if cacheResult != "HIT" {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			var err error
			result, err = db.QueryHistory(ctx, query)
			cancel()
			if err != nil {
				writeJSON(w, r, http.StatusServiceUnavailable, apiError{Code: "history_unavailable", Message: "Historical storage is temporarily unavailable"})
				return
			}
			if cacheResult == "MISS" {
				cache.Set(r.Context(), key, result, 8*time.Second)
			}
		}
		writeJSON(w, r, http.StatusOK, result)
	})
}

func historyQuery(raw string, now time.Time) (history.Query, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil || len(values) != 4 || len(values["from"]) != 1 || len(values["to"]) != 1 ||
		len(values["service"]) != 1 || len(values["interval"]) != 1 {
		return history.Query{}, false
	}
	from, fromErr := time.Parse(time.RFC3339, values.Get("from"))
	to, toErr := time.Parse(time.RFC3339, values.Get("to"))
	service := values.Get("service")
	interval := map[string]int{"1m": 60, "5m": 300, "15m": 900}[values.Get("interval")]
	span := to.Sub(from)
	if fromErr != nil || toErr != nil || from.Nanosecond() != 0 || to.Nanosecond() != 0 || span <= 0 ||
		span > 24*time.Hour || to.After(now.Add(time.Minute)) || service != telemetry.Service || interval == 0 ||
		span > 240*time.Duration(interval)*time.Second {
		return history.Query{}, false
	}
	return history.Query{Service: service, From: from.UTC(), To: to.UTC(), IntervalSeconds: interval}, true
}
