package syncer

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// TriggerFunc executes a single LDAP sync against Pocket ID.
type TriggerFunc func(ctx context.Context) error

// Debouncer coalesces rapid trigger signals and runs syncs serially.
// If another trigger arrives while a sync is in flight, one trailing sync runs afterwards.
type Debouncer struct {
	debounce    time.Duration
	syncTimeout time.Duration
	triggerFn   TriggerFunc
	logger      *slog.Logger

	notifyCh chan string
	waitCh   chan chan error
	wg       sync.WaitGroup
}

// NewDebouncer creates a new Debouncer. Call Run(ctx) in a goroutine to process triggers.
func NewDebouncer(debounce, syncTimeout time.Duration, triggerFn TriggerFunc, logger *slog.Logger) *Debouncer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Debouncer{
		debounce:    debounce,
		syncTimeout: syncTimeout,
		triggerFn:   triggerFn,
		logger:      logger,
		notifyCh:    make(chan string, 16),
		waitCh:      make(chan chan error, 16),
	}
}

// Notify schedules a debounced sync (non-blocking).
func (d *Debouncer) Notify(reason string) {
	select {
	case d.notifyCh <- reason:
	default:
	}
}

// SyncNow executes a sync immediately (waiting for completion) and returns its result.
func (d *Debouncer) SyncNow(ctx context.Context) error {
	resCh := make(chan error, 1)
	select {
	case d.waitCh <- resCh:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-resCh:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run processes queued notifications until ctx is canceled.
func (d *Debouncer) Run(ctx context.Context) {
	d.wg.Add(1)
	defer d.wg.Done()

	var timer *time.Timer
	var timerCh <-chan time.Time
	var pendingReason string

	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerCh = nil
		}
	}
	defer stopTimer()

	for {
		select {
		case <-ctx.Done():
			return

		case reason := <-d.notifyCh:
			pendingReason = reason
			if d.debounce <= 0 {
				_ = d.execSync(ctx, pendingReason)
				continue
			}
			stopTimer()
			timer = time.NewTimer(d.debounce)
			timerCh = timer.C

		case <-timerCh:
			timer = nil
			timerCh = nil
			_ = d.execSync(ctx, pendingReason)

		case resCh := <-d.waitCh:
			stopTimer()
			resCh <- d.execSync(ctx, "manual-sync")
		}
	}
}

func (d *Debouncer) execSync(parent context.Context, reason string) error {
	ctx, cancel := context.WithTimeout(parent, d.syncTimeout)
	defer cancel()

	start := time.Now()
	err := d.triggerFn(ctx)
	if err != nil {
		d.logger.Error("ldap sync failed", "reason", reason, "duration", time.Since(start), "error", err)
		return err
	}
	d.logger.Info("ldap sync completed", "reason", reason, "duration", time.Since(start))
	return nil
}
