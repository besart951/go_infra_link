package planning

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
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

func TestDesignationCodesAndComputedDesignation(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	users := access.Store{Pool: pool}
	id := rand.Text()
	token, err := users.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	change := func(c Change) (Result, error) {
		c.Operation = rand.Text()
		return store.CompanyCatalogChange(ctx, token, ws.TenantID, c)
	}
	pu, err := change(Change{Action: "catalog.create", Kind: "system_part", Name: "Pumpe", Code: "pu"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = change(Change{Action: "catalog.create", Kind: "system_part", Name: "Puffer", Code: "PU"}); !errors.As(err, new(editor.Invalid)) {
		t.Fatal("duplicate code accepted", err)
	}
	derived, err := change(Change{Action: "catalog.create", Kind: "system_part", Name: "Pumpengruppe"})
	if err != nil {
		t.Fatal(err)
	}
	fue, err := change(Change{Action: "catalog.create", Kind: "device_type", Name: "Fühler", Parent: pu.ID, Code: "FUE"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := store.CompanyCatalog(ctx, token, ws.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, e := range state.Catalog {
		codes[e.ID] = e.Code
	}
	if codes[pu.ID] != "PU" || codes[derived.ID] != "PUM" || codes[fue.ID] != "FUE" {
		t.Fatal("codes", codes)
	}

	// Building G100 group 1, SPS system 1 under controller AAA give the original designation.
	project := ws.ProjectID
	node := func(c Change) Result {
		t.Helper()
		c.Operation = rand.Text()
		r, err := store.Change(ctx, token, project, c)
		if err != nil {
			t.Fatal(c.Kind, err)
		}
		return r
	}
	var systemType string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM planning_catalog WHERE tenant_id=$1 AND kind='system_type' LIMIT 1", ws.TenantID).Scan(&systemType); err != nil {
		t.Fatal(err)
	}
	building := node(Change{Action: "node.create", Kind: "building", Name: "Haus", Details: &StructureDetails{Code: "G100", BuildingGroup: 1}})
	cabinet := node(Change{Action: "node.create", Kind: "cabinet", Name: "SC1", Parent: building.ID, Details: &StructureDetails{Number: "1"}})
	controller := node(Change{Action: "node.create", Kind: "controller", Name: "DDC", Parent: cabinet.ID, Details: &StructureDetails{GADevice: "AAA"}})
	system := node(Change{Action: "node.create", Kind: "system", Name: "Heizung", Parent: controller.ID, SystemType: systemType, Details: &StructureDetails{Number: "1"}})
	var device string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND kind='device' LIMIT 1", ws.TenantID, project).Scan(&device); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE editor_rows SET fields=fields||jsonb_build_object('systemPartId',$3::text,'apparatId',$4::text,'number','3') WHERE tenant_id=$1 AND id=$2`, ws.TenantID, device, pu.ID, fue.ID); err != nil {
		t.Fatal(err)
	}
	node(Change{Action: "device.assign", ID: device, Parent: system.ID, Revision: 1})
	var designation string
	if err = pool.QueryRow(ctx, "SELECT coalesce(device_designation($1,$2),'')", ws.TenantID, device).Scan(&designation); err != nil {
		t.Fatal(err)
	}
	if designation != "G100_1_0001_AAA_PUFUE03" {
		t.Fatal("designation", designation)
	}
}
