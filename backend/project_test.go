package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/besart951/go_infra_link/backend/db"
	"github.com/besart951/go_infra_link/backend/projects"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPreviewDisabled(t *testing.T) {
	r := httptest.NewRecorder()
	handler(nil, false).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/demo/project", nil))
	if r.Code != 404 {
		t.Fatalf("preview status %d", r.Code)
	}
}

func TestPostgresProject(t *testing.T) {
	url := os.Getenv("INFRALINK_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set INFRALINK_TEST_DATABASE_URL to a disposable infralink_test database")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(url)
	if err != nil || !localFixtureTarget(config, "infralink_test") {
		t.Fatal("expected disposable infralink_test database")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for range 2 {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
		if err := projects.SeedPreview(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	request := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler(pool, true).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/demo/project", nil))
		return w
	}
	w := request()
	var got projects.Project
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || got.ID != "00000000-0000-4000-8000-000000000002" || got.Name != "Schulhaus Sonnenrain" {
		t.Fatalf("unexpected preview %d %+v", w.Code, got)
	}
	pool.Close()
	w = request()
	if w.Code != 503 || w.Body.String() != "{\"code\":\"project_unavailable\"}\n" {
		t.Fatalf("unexpected error response: %d %s", w.Code, w.Body)
	}
}

func TestFixtureTarget(t *testing.T) {
	for _, host := range []string{"db.example", "127.0.0.1"} {
		for _, name := range []string{"production", "infralink_test"} {
			config, err := pgxpool.ParseConfig("postgres://" + host + "/" + name + "?sslmode=disable")
			if err != nil {
				t.Fatal(err)
			}
			if got := localFixtureTarget(config, "infralink_test"); got != (host == "127.0.0.1" && name == "infralink_test") {
				t.Fatalf("unexpected fixture decision for %s/%s", host, name)
			}
		}
	}
}
