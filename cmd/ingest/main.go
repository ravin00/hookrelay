// Command ingest is the webhook ingestion API. PR-02 skeleton: it loads config,
// opens the Postgres pool, pings, and prints "db ok". The HTTP server and
// graceful shutdown arrive in PR-03.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ravin00/hookrelay/internal/config"
	"github.com/ravin00/hookrelay/internal/storage"
)

func main() {
	if err := run(); err != nil {
		slog.Error("ingest: fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLevel(cfg.LogLevel),
	})))

	// Cancelled on SIGINT/SIGTERM; PR-03 uses it to drain the HTTP server.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := storage.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	fmt.Println("db ok")
	return nil
}

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
