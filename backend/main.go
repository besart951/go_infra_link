package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/besart951/go_infra_link/backend/billing"
	"github.com/besart951/go_infra_link/backend/db"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/jobs"
	"github.com/besart951/go_infra_link/backend/notices"
	"github.com/besart951/go_infra_link/backend/organization"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/besart951/go_infra_link/backend/profiles"
	"github.com/besart951/go_infra_link/backend/projects"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func handler(pool *pgxpool.Pool, preview bool) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeJSON(w, 503, map[string]string{"code": "unavailable"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if preview {
		mux.HandleFunc("GET /api/demo/project", func(w http.ResponseWriter, r *http.Request) {
			p, err := projects.Preview(r.Context(), pool)
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, 404, map[string]string{"code": "project_not_found"})
				return
			}
			if err != nil {
				writeJSON(w, 503, map[string]string{"code": "project_unavailable"})
				return
			}
			writeJSON(w, 200, p)
		})
	}
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func localFixtureTarget(config *pgxpool.Config, name string) bool {
	c := config.ConnConfig
	ip := net.ParseIP(c.Host)
	return ip != nil && ip.IsLoopback() && c.Database == name && len(c.Fallbacks) == 0
}

func run(ctx context.Context) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	preview := os.Getenv("INFRALINK_DEV_PREVIEW") == "1"
	if preview && !localFixtureTarget(config, "infralink_dev") && !localFixtureTarget(config, "infralink_test") {
		return errors.New("preview requires a loopback fixture database and sslmode=disable")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return errors.New("database connection failed")
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return errors.New("database migration failed")
	}
	if preview {
		if err := projects.SeedPreview(ctx, pool); err != nil {
			return errors.New("preview initialization failed")
		}
	}
	addr := os.Getenv("INFRALINK_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8780"
	}
	mux := handler(pool, preview)
	discovery, cancel := context.WithTimeout(ctx, 15*time.Second)
	identity, err := auth.New(discovery, access.Store{Pool: pool}, auth.Config{Origin: os.Getenv("INFRALINK_PUBLIC_ORIGIN"), Issuer: os.Getenv("INFRALINK_OIDC_ISSUER"), ClientID: os.Getenv("INFRALINK_OIDC_CLIENT_ID"), ClientSecret: os.Getenv("INFRALINK_OIDC_CLIENT_SECRET")})
	cancel()
	if err != nil {
		return err
	}
	identity.Routes(mux)
	organization.Store{Pool: pool}.Routes(mux, identity)
	billingFixture := preview && os.Getenv("INFRALINK_BILLING_FIXTURE") == "1"
	if billingFixture && (!strings.HasPrefix(os.Getenv("INFRALINK_PUBLIC_ORIGIN"), "http://127.0.0.1:") || !strings.HasPrefix(addr, "127.0.0.1:")) {
		return errors.New("local billing fixtures require loopback web and API origins")
	}
	billingStore := billing.Store{Pool: pool}
	signingKey := billing.FixtureKey(os.Getenv("INFRALINK_BILLING_FIXTURE_SEED"))
	if billingFixture && signingKey == "" {
		return errors.New("missing local fixture signing configuration")
	}
	billingStore.Routes(mux, identity, billingFixture, signingKey)
	if billingFixture {
		go billingStore.RunFixtureRecovery(ctx, signingKey)
	}
	editor.Store{Pool: pool}.Routes(mux, identity)
	planning.Store{Pool: pool}.Routes(mux, identity)
	planning.Store{Pool: pool}.CompanyRoutes(mux, identity)
	planning.Store{Pool: pool}.TemplateRoutes(mux, identity)
	profiles.Store{Pool: pool}.Routes(mux, identity)
	jobs.Store{Pool: pool}.Routes(mux, identity)
	notices.Store{Pool: pool}.Routes(mux, identity)
	server := http.Server{Addr: addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return fmt.Errorf("http listener: %w", err)
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(stop)
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}
