// Command demo-customer provisions a synthetic company in the loopback smoke stack.
package main

import (
	"context"
	"fmt"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"os"
)

func run(ctx context.Context) error {
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("invalid database settings")
	}
	c := cfg.ConnConfig
	ip := net.ParseIP(c.Host)
	if ip == nil || !ip.IsLoopback() || len(c.Fallbacks) != 0 || (c.Database != "infralink_dev" && c.Database != "infralink_test") {
		return fmt.Errorf("requires disposable loopback database")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := access.ProvisionCustomer(ctx, tx, access.CustomerStart{Reference: "fixture-customer", Email: "live-owner-touch@example.test", Company: "Alpenplanung", Project: "Spital West"})
		return err
	})
}
func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "fixture provisioning failed")
		os.Exit(1)
	}
}
