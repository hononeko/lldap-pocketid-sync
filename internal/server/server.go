package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
)

// SyncController abstracts the debounced sync trigger for HTTP handlers.
type SyncController interface {
	Notify(reason string)
	SyncNow(ctx context.Context) error
}

// NewHandler builds the HTTP mux for health probes and manual sync webhooks.
func NewHandler(ctrl SyncController, ready *atomic.Bool) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if ready != nil && !ready.Load() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	mux.HandleFunc("POST /sync", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("wait") == "true" {
			if err := ctrl.SyncNow(r.Context()); err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]string{"status": "error", "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "synced"})
			return
		}
		ctrl.Notify("webhook")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
	})

	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
