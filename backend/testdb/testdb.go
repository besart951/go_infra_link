// Package testdb opens only the disposable, loopback integration database.
package testdb

import (
	"context"
	"net"
	"os"
	"testing"

	"github.com/besart951/go_infra_link/backend/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("INFRALINK_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set INFRALINK_TEST_DATABASE_URL to run disposable PostgreSQL tests")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	c := config.ConnConfig
	ip := net.ParseIP(c.Host)
	if ip == nil || !ip.IsLoopback() || c.Database != "infralink_test" || len(c.Fallbacks) != 0 {
		t.Fatal("disposable loopback infralink_test database required")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = db.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
