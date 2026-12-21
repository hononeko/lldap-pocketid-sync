package syncer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestDebouncerCoalescesBurst(t *testing.T) {
	var calls atomic.Int32
	done := make(chan struct{}, 5)

	d := NewDebouncer(40*time.Millisecond, time.Second, func(_ context.Context) error {
		calls.Add(1)
		done <- struct{}{}
		return nil
	}, quietLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)

	for range 5 {
		d.Notify("users")
		time.Sleep(5 * time.Millisecond)
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for debounced sync")
	}

	time.Sleep(80 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced sync, got %d", got)
	}
}

func TestDebouncerSyncNowReturnsError(t *testing.T) {
	wantErr := errors.New("sync error")
	d := NewDebouncer(time.Second, time.Second, func(_ context.Context) error {
		return wantErr
	}, quietLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)

	if err := d.SyncNow(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("got err %v, want %v", err, wantErr)
	}
}

func TestDebouncerZeroDebounce(t *testing.T) {
	done := make(chan struct{}, 1)
	d := NewDebouncer(0, time.Second, func(_ context.Context) error {
		done <- struct{}{}
		return nil
	}, quietLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)

	d.Notify("immediate")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for immediate sync")
	}
}
