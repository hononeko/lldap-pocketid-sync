package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/hononeko/lldap-pocketid-sync/internal/config"
	"github.com/hononeko/lldap-pocketid-sync/internal/listener"
	"github.com/hononeko/lldap-pocketid-sync/internal/pocketid"
	"github.com/hononeko/lldap-pocketid-sync/internal/server"
	"github.com/hononeko/lldap-pocketid-sync/internal/syncer"
)

var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	logger.Info("starting lldap-pocketid-sync",
		"version", version,
		"channel", cfg.PGChannel,
		"pocketid_url", cfg.PocketIDURL,
		"listen_addr", cfg.ListenAddr,
		"debounce", cfg.DebounceDuration,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := pocketid.NewClient(
		cfg.PocketIDURL,
		cfg.PocketIDTokenURL,
		cfg.PocketIDClientID,
		cfg.PocketIDClientSecret,
		cfg.PocketIDScope,
		cfg.PocketIDResource,
		&http.Client{Timeout: cfg.SyncTimeout},
	)

	debouncer := syncer.NewDebouncer(cfg.DebounceDuration, cfg.SyncTimeout, client.TriggerLDAPSync, logger)
	go debouncer.Run(ctx)

	if cfg.TriggerOnStart {
		debouncer.Notify("startup")
	}

	var ready atomic.Bool
	pgListener := listener.New(cfg.DatabaseURL, cfg.PGChannel, func(payload string) {
		debouncer.Notify("pg_notify:" + payload)
	}, &ready, logger)
	go pgListener.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           server.NewHandler(debouncer, &ready),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server failed", "error", err)
		os.Exit(1)
	}
}
