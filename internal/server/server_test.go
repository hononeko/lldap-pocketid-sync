package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

type stubController struct {
	notified atomic.Int32
	syncErr  error
}

func (s *stubController) Notify(_ string)             { s.notified.Add(1) }
func (s *stubController) SyncNow(context.Context) error { return s.syncErr }

func TestHandlers(t *testing.T) {
	ctrl := &stubController{}
	var ready atomic.Bool
	h := NewHandler(ctrl, &ready)

	// /healthz always 200
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("healthz got %d, want 200", rr.Code)
	}

	// /readyz 503 until ready=true
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz(false) got %d, want 503", rr.Code)
	}
	ready.Store(true)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("readyz(true) got %d, want 200", rr.Code)
	}

	// POST /sync async queues
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/sync", nil))
	if rr.Code != http.StatusAccepted || ctrl.notified.Load() != 1 {
		t.Fatalf("async sync got code=%d notified=%d", rr.Code, ctrl.notified.Load())
	}

	// POST /sync?wait=true succeeds
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/sync?wait=true", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("sync wait got %d, want 200", rr.Code)
	}

	// POST /sync?wait=true propagates error as 502
	ctrl.syncErr = errors.New("upstream down")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/sync?wait=true", nil))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("sync wait error got %d, want 502", rr.Code)
	}
}
