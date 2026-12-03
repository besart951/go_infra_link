package planning

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestCompanyCatalogScopeHistoryRestoreAndInvalidation(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	users := access.Store{Pool: pool}
	login := func() (string, access.Workspace) {
		t.Helper()
		id := rand.Text()
		token, err := users.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := users.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, ws
	}
	admin, company := login()
	tenant := company.TenantID
	change := func(token string, c Change) (Result, error) {
		c.Operation = rand.Text()
		return store.CompanyCatalogChange(ctx, token, tenant, c)
	}

	part, err := change(admin, Change{Action: "catalog.create", Kind: "system_part", Name: "Lüftung"})
	if err != nil {
		t.Fatal(err)
	}
	// Retrying the same operation returns the first result without a second entry.
	retry := Change{Operation: rand.Text(), Action: "catalog.create", Kind: "system_part", Name: "Kälte"}
	first, err := store.CompanyCatalogChange(ctx, admin, tenant, retry)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.CompanyCatalogChange(ctx, admin, tenant, retry)
	if err != nil || again != first {
		t.Fatal("retry not idempotent", again, first, err)
	}
	renamed, err := change(admin, Change{Action: "catalog.update", ID: part.ID, Revision: part.Revision, Name: "Lüftung Nord"})
	if err != nil {
		t.Fatal(err)
	}

	// A member without administration reads but cannot change master data.
	member, own := login()
	if _, err = pool.Exec(ctx, "INSERT INTO memberships(tenant_id,person_id) SELECT $1,person_id FROM sessions WHERE token_hash=$2", tenant, access.Digest(member)); err != nil {
		t.Fatal(err)
	}
	if _, err = store.CompanyCatalog(ctx, member, tenant); !errors.Is(err, access.ErrDenied) {
		t.Fatal("catalogue readable for a company the session has not selected", err)
	}
	if _, err = pool.Exec(ctx, "UPDATE sessions SET tenant_id=$1,project_id=NULL WHERE token_hash=$2", tenant, access.Digest(member)); err != nil {
		t.Fatal(err)
	}
	read, err := store.CompanyCatalog(ctx, member, tenant)
	if err != nil || read.CanManage || len(read.Catalog) < 2 {
		t.Fatal("member read", read, err)
	}
	if _, err = change(member, Change{Action: "catalog.create", Kind: "system_part", Name: "Fremd"}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("member changed master data", err)
	}
	// Another company sees nothing.
	if _, err = store.CompanyCatalog(ctx, admin, own.TenantID); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign company readable", err)
	}

	history, err := store.CatalogHistory(ctx, admin, tenant, part.ID)
	if err != nil || len(history) != 2 || history[0].Operation != "catalog.update" || history[1].Operation != "catalog.create" {
		t.Fatal("history", history, err)
	}
	var cursor int64
	if err = pool.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1", tenant).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	// Restoring the original name adds a revision; a stale revision is refused.
	if _, err = change(admin, Change{Action: "catalog.restore", ID: part.ID, Entry: history[1].ID, Revision: part.Revision}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale restore accepted", err)
	}
	restored, err := change(admin, Change{Action: "catalog.restore", ID: part.ID, Entry: history[1].ID, Revision: renamed.Revision})
	if err != nil || restored.Revision != renamed.Revision+1 {
		t.Fatal("restore", restored, err)
	}
	state, err := store.CompanyCatalog(ctx, admin, tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range state.Catalog {
		if entry.ID == part.ID && entry.Name != "Lüftung" {
			t.Fatal("restore kept name", entry.Name)
		}
	}
	var after int64
	if err = pool.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1", tenant).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after <= cursor {
		t.Fatal("open editors were not invalidated")
	}
	// A referenced entry stays and reports its usage.
	if _, err = change(admin, Change{Action: "catalog.create", Kind: "device_type", Name: "Ventilator", Parent: part.ID}); err != nil {
		t.Fatal(err)
	}
	var used InUse
	if _, err = change(admin, Change{Action: "catalog.delete", ID: part.ID, Revision: restored.Revision}); !errors.As(err, &used) || used.Count < 1 {
		t.Fatal("referenced entry deletable", err)
	}
}
