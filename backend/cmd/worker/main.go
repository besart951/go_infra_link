package main

import (
	"context"
	"github.com/besart951/go_infra_link/backend/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("worker requires a database")
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		slog.Error("worker database configuration invalid")
		os.Exit(1)
	}
	defer pool.Close()
	if err = (jobs.Store{Pool: pool}).Run(ctx); err != nil {
		slog.Error("worker stopped")
		os.Exit(1)
	}
}
