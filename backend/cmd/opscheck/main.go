package main

import (
	"context"
	"encoding/json"
	"github.com/besart951/go_infra_link/backend/ops"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if os.Getenv("DATABASE_URL") == "" {
		os.Exit(2)
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		os.Exit(2)
	}
	defer pool.Close()
	signals, err := ops.Check(ctx, pool)
	if err != nil {
		os.Exit(2)
	}
	if json.NewEncoder(os.Stdout).Encode(signals) != nil {
		os.Exit(2)
	}
	if signals != (ops.Signals{}) {
		os.Exit(1)
	}
}
