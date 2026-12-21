package pocketid

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTriggerLDAPSyncCachesTokenAndRetriesOn401(t *testing.T) {
	var tokenCalls atomic.Int32
	var syncCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/oidc/token":
			n := tokenCalls.Add(1)
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			user, pass, ok := r.BasicAuth()
			if !ok || user != "cid" || pass != "csec" ||
				r.Form.Get("grant_type") != "client_credentials" ||
				r.Form.Get("scope") != "config:write" ||
				r.Form.Get("resource") != "https://id.kerrlab.app/api" {
				http.Error(w, "bad creds", http.StatusUnauthorized)
				return
			}
			tok := "tok-1"
			if n > 1 {
				tok = "tok-2"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": tok,
				"expires_in":   3600,
			})
		case ldapSyncPath:
			call := syncCalls.Add(1)
			auth := r.Header.Get("Authorization")
			if call == 3 && auth == "Bearer tok-1" {
				http.Error(w, "expired", http.StatusUnauthorized)
				return
			}
			if auth != "Bearer tok-1" && auth != "Bearer tok-2" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.URL+"/api/oidc/token", "cid", "csec", "config:write", "https://id.kerrlab.app/api", srv.Client())

	// First two calls reuse cached tok-1.
	if err := client.TriggerLDAPSync(context.Background()); err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if err := client.TriggerLDAPSync(context.Background()); err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected 1 token fetch, got %d", tokenCalls.Load())
	}

	// Third sync hits 401 -> refreshes token -> retries and succeeds.
	if err := client.TriggerLDAPSync(context.Background()); err != nil {
		t.Fatalf("third sync (with 401 retry) failed: %v", err)
	}
	if tokenCalls.Load() != 2 {
		t.Fatalf("expected 2 token fetches, got %d", tokenCalls.Load())
	}
	if syncCalls.Load() != 4 {
		t.Fatalf("expected 4 sync HTTP attempts, got %d", syncCalls.Load())
	}
}

func TestTriggerLDAPSyncErrors(t *testing.T) {
	t.Run("token endpoint 500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer srv.Close()
		c := NewClient(srv.URL, srv.URL+"/api/oidc/token", "cid", "csec", "", "", srv.Client())
		if err := c.TriggerLDAPSync(context.Background()); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("sync endpoint 500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/oidc/token" {
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 10})
				return
			}
			http.Error(w, "sync failed", http.StatusInternalServerError)
		}))
		defer srv.Close()
		c := NewClient(srv.URL, srv.URL+"/api/oidc/token", "cid", "csec", "", "", srv.Client())
		if err := c.TriggerLDAPSync(context.Background()); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("empty access token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": ""})
		}))
		defer srv.Close()
		c := NewClient(srv.URL, srv.URL+"/api/oidc/token", "cid", "csec", "", "", srv.Client())
		if err := c.TriggerLDAPSync(context.Background()); err == nil {
			t.Fatal("expected error for empty access token")
		}
	})
}
