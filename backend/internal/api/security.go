package api

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// LocalOnly guards the loopback API and its same-origin dashboard proxy.
func LocalOnly(next http.Handler) http.Handler {
	active := make(chan struct{}, 64)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if !localHost(r.Host) {
			writeJSON(w, r, http.StatusForbidden, apiError{Code: "invalid_host", Message: "Use the local CloudPulse address"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !localMutation(r) {
			writeJSON(w, r, http.StatusForbidden, apiError{Code: "invalid_origin", Message: "Use the same-origin CloudPulse dashboard"})
			return
		}
		if len(r.URL.RawQuery) > 4096 {
			writeJSON(w, r, http.StatusRequestURITooLong, apiError{Code: "query_too_long", Message: "Query string exceeds 4096 bytes"})
			return
		}
		if r.URL.Path != "/api/health" {
			select {
			case active <- struct{}{}:
				defer func() { <-active }()
			default:
				w.Header().Set("Retry-After", "1")
				writeJSON(w, r, http.StatusServiceUnavailable, apiError{Code: "busy", Message: "Retry shortly"})
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func localHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	switch strings.ToLower(name) {
	case "localhost", "api":
		return true
	}
	addr, err := netip.ParseAddr(strings.Trim(name, "[]"))
	return err == nil && addr.IsLoopback()
}

func localMutation(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true // Local CLI requests have no browser Origin.
	}
	if len(origins) != 1 {
		return false
	}
	origin, err := url.Parse(origins[0])
	return err == nil && origin.Scheme == "http" && origin.User == nil &&
		origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" &&
		strings.EqualFold(origin.Host, r.Host)
}
