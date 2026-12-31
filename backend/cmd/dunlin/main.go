// Command dunlin runs the Dunlin backend server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/teemosun/dunlin/backend/internal/app"
	"github.com/teemosun/dunlin/backend/internal/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "dunlin: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, app.Options{Config: cfg, Logger: logger})
	if err != nil {
		return err
	}
	defer func() {
		if err := application.Close(); err != nil {
			logger.Error("close database failed", "error", err)
		}
	}()

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.ListenAddr, err)
	}

	srv := &http.Server{
		Handler:           application.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	logger.Info("dunlin started",
		"addr", listener.Addr().String(),
		"data_dir", cfg.DataDir,
		"db_path", cfg.DBPath,
		"public_url", cfg.PublicURL,
		"trusted_proxies", len(cfg.TrustedProxies),
		"setup_token_required", cfg.SetupToken != "",
		"session_ttl", cfg.SessionTTL.String(),
	)

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	stop()
	logger.Info("shutdown signal received", "timeout", cfg.ShutdownTimeout.String())

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	var shutdownErr error
	var wg sync.WaitGroup
	var httpErr, termErr error
	// Stop accepting new connections / wait for in-flight HTTP requests, and
	// in parallel end live terminal sessions with reason server_shutdown.
	// Hijacked WebSocket connections are not tracked by http.Server.Shutdown,
	// so the terminal manager closes them explicitly; sessions are not
	// restored after a restart.
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown timed out; closing connections", "error", err)
			_ = srv.Close()
			httpErr = fmt.Errorf("graceful shutdown: %w", err)
		}
	}()
	go func() {
		defer wg.Done()
		if err := application.Shutdown(shutdownCtx); err != nil {
			logger.Error("terminal session shutdown failed", "error", err)
			termErr = fmt.Errorf("terminal shutdown: %w", err)
		}
	}()
	wg.Wait()
	if httpErr != nil {
		shutdownErr = httpErr
	} else if termErr != nil {
		shutdownErr = termErr
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	if shutdownErr != nil {
		return shutdownErr
	}
	logger.Info("shutdown complete")
	return nil
}
