package listener

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeConn struct {
	execSQL  string
	execErr  error
	notifs   []*pgconn.Notification
	waitErr  error
	idx      int
	closed   atomic.Bool
}

func (f *fakeConn) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.execSQL = sql
	return pgconn.CommandTag{}, f.execErr
}

func (f *fakeConn) WaitForNotification(ctx context.Context) (*pgconn.Notification, error) {
	if f.idx < len(f.notifs) {
		n := f.notifs[f.idx]
		f.idx++
		return n, nil
	}
	if f.waitErr != nil {
		return nil, f.waitErr
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func (f *fakeConn) Close(context.Context) error {
	f.closed.Store(true)
	return nil
}

func TestPostgresListenerReconnectsAndDeliversNotifications(t *testing.T) {
	var ready atomic.Bool
	got := make(chan string, 2)
	var dials atomic.Int32

	conn := &fakeConn{
		notifs: []*pgconn.Notification{{Channel: "lldap_changed", Payload: "users"}},
	}

	l := New("postgres://test", "lldap_changed", func(p string) { got <- p }, &ready, slog.New(slog.NewTextHandler(io.Discard, nil)))
	l.initBackoff = 5 * time.Millisecond
	l.maxBackoff = 10 * time.Millisecond
	l.dial = func(context.Context, string) (PGConn, error) {
		if dials.Add(1) == 1 {
			return nil, errors.New("temporary dial failure")
		}
		return conn, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		l.Run(ctx)
		close(done)
	}()

	select {
	case payload := <-got:
		if payload != "users" {
			t.Fatalf("got payload %q, want users", payload)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for notification")
	}

	if conn.execSQL != `LISTEN "lldap_changed"` {
		t.Fatalf("unexpected listen SQL: %q", conn.execSQL)
	}
	if !ready.Load() {
		t.Fatal("expected ready=true while connected")
	}

	cancel()
	<-done
	if ready.Load() {
		t.Fatal("expected ready=false after shutdown")
	}
	if !conn.closed.Load() {
		t.Fatal("expected connection to be closed")
	}
}
