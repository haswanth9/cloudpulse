package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/ops"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func RegisterOperations(router *http.ServeMux, monitor *ops.Monitor, store *ops.Store, metrics *telemetry.Store) {
	router.HandleFunc("GET /api/operations/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, http.StatusOK, monitor.Read())
	})
	service := func() map[string]any {
		health, summary := metrics.Snapshot(time.Now(), 60)
		status := "unknown"
		if health.Status == "disconnected" {
			status = "unavailable"
		}
		if health.Status == "healthy" && summary.Local.ErrorRatePercent != nil {
			status = "healthy"
			if *summary.Local.ErrorRatePercent > 5 {
				status = "degraded"
			}
		}
		out := map[string]any{"name": telemetry.Service, "status": status, "pipeline": health.Status, "lastSampleAt": health.LastSampleAt}
		if health.Status == "healthy" {
			out["summary"] = summary
		}
		return out
	}
	router.HandleFunc("GET /api/operations/services", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, http.StatusOK, []map[string]any{service()})
	})
	router.HandleFunc("GET /api/operations/services/{name}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("name") != telemetry.Service {
			operationError(w, r, ops.ErrMissing)
			return
		}
		writeJSON(w, r, http.StatusOK, service())
	})
	handle := func(pattern string, action func(context.Context, http.ResponseWriter, *http.Request) error) {
		router.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				operationError(w, r, errors.New("operations storage disabled"))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if err := action(ctx, w, r); err != nil {
				operationError(w, r, err)
			}
		})
	}
	handle("GET /api/operations/rules", func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		rules, err := store.Rules(ctx)
		if err == nil {
			writeJSON(w, r, http.StatusOK, rules)
		}
		return err
	})
	save := func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		var config ops.Config
		if !decodeOperation(w, r, &config) {
			return ops.ErrInvalid
		}
		var id int64
		if r.Method == http.MethodPut {
			id = operationID(r)
			if id == 0 {
				return ops.ErrInvalid
			}
		}
		rule, err := store.SaveRule(ctx, id, config)
		if err == nil {
			status := http.StatusOK
			if id == 0 {
				status = http.StatusCreated
			}
			writeJSON(w, r, status, rule)
		}
		return err
	}
	handle("POST /api/operations/rules", save)
	handle("PUT /api/operations/rules/{id}", save)
	handle("GET /api/operations/alerts", func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		alerts, err := store.Alerts(ctx)
		if err == nil {
			writeJSON(w, r, http.StatusOK, alerts)
		}
		return err
	})
	handle("POST /api/operations/alerts/{id}/acknowledge", func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		var input struct{}
		id := operationID(r)
		if id == 0 || !decodeOperation(w, r, &input) {
			return ops.ErrInvalid
		}
		if err := store.Acknowledge(ctx, id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	handle("GET /api/operations/events", func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		filter, ok := operationFilter(r.URL.RawQuery)
		if !ok {
			return ops.ErrInvalid
		}
		page, err := store.Events(ctx, filter, time.Now())
		if err == nil {
			writeJSON(w, r, http.StatusOK, page)
		}
		return err
	})
}

func decodeOperation(w http.ResponseWriter, r *http.Request, out any) bool {
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || content != "application/json" {
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return false
	}
	if _, isConfig := out.(*ops.Config); isConfig && len(fields) != 10 {
		return false
	}
	for _, field := range fields {
		if bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
			return false
		}
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return false
	}
	return d.Decode(new(any)) == io.EOF
}

func operationID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

func operationFilter(raw string) (ops.EventFilter, bool) {
	q, err := url.ParseQuery(raw)
	f := ops.EventFilter{Hours: 24, Limit: 25}
	if err != nil {
		return f, false
	}
	for key, values := range q {
		if len(values) != 1 {
			return f, false
		}
		value := values[0]
		switch key {
		case "severity":
			if value != "info" && value != "warning" && value != "critical" {
				return f, false
			}
			f.Severity = value
		case "source":
			switch value {
			case "api", "postgres", "redis", "kafka", "collector", "pipeline", "alerts":
				f.Source = value
			default:
				return f, false
			}
		case "type":
			switch value {
			case "health_changed", "records_rejected", "alert_triggered", "alert_acknowledged", "alert_resolved", "rule_saved":
				f.Type = value
			default:
				return f, false
			}
		case "q":
			if len(value) > 80 {
				return f, false
			}
			f.Search = strings.TrimSpace(value)
		case "hours", "limit", "before":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 1 {
				return f, false
			}
			switch key {
			case "hours":
				if n > 168 {
					return f, false
				}
				f.Hours = int(n)
			case "limit":
				if n > 50 {
					return f, false
				}
				f.Limit = int(n)
			case "before":
				f.Before = n
			}
		default:
			return f, false
		}
	}
	return f, true
}

func operationError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusServiceUnavailable
	code, message := "operations_unavailable", "Operations data is temporarily unavailable"
	switch {
	case errors.Is(err, ops.ErrInvalid):
		status, code, message = http.StatusBadRequest, "invalid_operation", "Invalid request or unavailable lifecycle action"
	case errors.Is(err, ops.ErrMissing):
		status, code, message = http.StatusNotFound, "not_found", "Operations record not found"
	case errors.Is(err, ops.ErrLimit):
		status, code, message = http.StatusConflict, "rule_limit", "The workspace already has 50 alert rules"
	}
	writeJSON(w, r, status, apiError{Code: code, Message: message})
}
