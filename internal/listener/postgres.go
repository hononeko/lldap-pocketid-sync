package listener

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	initialBackoff = 1 * time.Second
	maxBackoff     = 30 * time.Second
)

// PGConn is the minimal pgx.Conn subset used by the listener (enables unit tests).
type PGConn interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	WaitForNotification(ctx context.Context) (*pgconn.Notification, error)
	Close(ctx context.Context) error
}

// DialFunc establishes a PostgreSQL connection.
type DialFunc func(ctx context.Context, connString string) (PGConn, error)

// DefaultDial connects using pgx.Connect.
func DefaultDial(ctx context.Context, connString string) (PGConn, error) {
	return pgx.Connect(ctx, connString)
}

// PostgresListener maintains a persistent LISTEN session with backoff reconnect.
type PostgresListener struct {
	databaseURL string
	channel     string
	onNotify    func(payload string)
	ready       *atomic.Bool
	dial        DialFunc
	logger      *slog.Logger
	initBackoff time.Duration
	maxBackoff  time.Duration
}

// New creates a PostgresListener for the given channel.
func New(databaseURL, channel string, onNotify func(string), ready *atomic.Bool, logger *slog.Logger) *PostgresListener {
	if logger == nil {
		logger = slog.Default()
	}
	return &PostgresListener{
		databaseURL: databaseURL,
		channel:     channel,
		onNotify:    onNotify,
		ready:       ready,
		dial:        DefaultDial,
		logger:      logger,
		initBackoff: initialBackoff,
		maxBackoff:  maxBackoff,
	}
}

// Run blocks until ctx is canceled, automatically reconnecting on errors.
func (l *PostgresListener) Run(ctx context.Context) {
	backoff := l.initBackoff
	for {
		if ctx.Err() != nil {
			l.setReady(false)
			return
		}

		err := l.listenOnce(ctx)
		l.setReady(false)
		if ctx.Err() != nil {
			return
		}

		l.logger.Warn("postgres listener disconnected; reconnecting", "channel", l.channel, "backoff", backoff, "error", err)
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff = min(backoff*2, l.maxBackoff)
	}
}

func (l *PostgresListener) listenOnce(ctx context.Context) error {
	conn, err := l.dial(ctx, l.databaseURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	listenSQL := "LISTEN " + pgx.Identifier{l.channel}.Sanitize()
	if _, err := conn.Exec(ctx, listenSQL); err != nil {
		return fmt.Errorf("listen %s: %w", l.channel, err)
	}

	l.setReady(true)
	l.logger.Info("listening for postgres notifications", "channel", l.channel)

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait notification: %w", err)
		}
		l.logger.Info("received postgres notification", "channel", n.Channel, "payload", n.Payload)
		if l.onNotify != nil {
			l.onNotify(n.Payload)
		}
	}
}

func (l *PostgresListener) setReady(v bool) {
	if l.ready != nil {
		l.ready.Store(v)
	}
}
