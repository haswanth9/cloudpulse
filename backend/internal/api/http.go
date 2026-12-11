package api

import (
	"encoding/json"
	"net/http"
)

type Health struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

func Handler() http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(Health{Status: "ok", Service: "cloudpulse-api"})
	})
	return router
}
