package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalRequestBoundary(t *testing.T) {
	handler := LocalOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name, method, host, origin, fetchSite string
		status                                int
	}{
		{"local CLI", "POST", "127.0.0.1:5173", "", "", 204},
		{"same origin", "PUT", "localhost:5173", "http://localhost:5173", "same-origin", 204},
		{"proxy", "GET", "api:8080", "", "", 204},
		{"IPv6", "GET", "[::1]:8080", "", "", 204},
		{"wrong port", "POST", "localhost:5173", "http://localhost:8080", "", 403},
		{"cross site", "POST", "localhost:5173", "", "cross-site", 403},
		{"null origin", "POST", "localhost:5173", "null", "", 403},
		{"foreign host", "GET", "outside.invalid", "", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/operations/rules", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.status || res.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, headers = %v", res.Code, res.Header())
			}
		})
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest("GET", "http://localhost/api?x="+strings.Repeat("a", 4096), nil))
	if res.Code != http.StatusRequestURITooLong {
		t.Fatalf("large query status = %d", res.Code)
	}
}
