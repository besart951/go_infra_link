package transfer

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/billing"
	"github.com/besart951/go_infra_link/backend/db"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/jobs"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T, base *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	schema := "trial_" + strings.ToLower(rand.Text())
	safe := pgx.Identifier{schema}.Sanitize()
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+safe); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = base.Exec(context.Background(), "DROP SCHEMA "+safe+" CASCADE") })
	cfg := base.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.ConnConfig.RuntimeParams["timezone"] = "Europe/Zurich"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
func TestTwoCompanyCutoverAndReturn(t *testing.T) {
	ctx := context.Background()
	base := testdb.Open(t)
	source, target := isolated(t, base), isolated(t, base)
	pay := billing.Store{Pool: source}
	key := rand.Text()
	ownerEmail := "owner@example.test"
	order, err := pay.StartFixture(ctx, billing.Buyer{Email: ownerEmail, Company: "Alder", RequestID: "00000000-0000-4000-8000-000000000010", Token: key}, billing.Offer{Plan: "starter", Monthly: 14900, Setup: 45000, Seats: 2})
	if err != nil {
		t.Fatal(err)
	}
	event, err := pay.Simulate(ctx, order.ID, key, billing.FixtureAction{Action: "pay", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if err = pay.Reconcile(ctx, event, billing.FixtureState); err != nil {
		t.Fatal(err)
	}
	who := access.Identity{Issuer: "fixture", Subject: "owner", Email: ownerEmail}
	login := func(pool *pgxpool.Pool, who access.Identity) (string, access.Workspace) {
		t.Helper()
		s := access.Store{Pool: pool}
		token, err := s.StartSession(ctx, who, nil)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := s.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, ws
	}
	token, a := login(source, who)
	otherToken, b := login(source, access.Identity{Issuer: "fixture", Subject: "other", Email: "other@example.test"})
	project := a.Projects[0].ID
	tenant := a.TenantID
	device, err := (editor.Store{Pool: source}).Create(ctx, token, project, editor.NewRow{Kind: "device", Values: map[string]string{"designation": "T01", "name": "Temperatur"}, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	legacy := newLegacyTrial(t, isolated(t, base), tenant, project, device.Row.ID, b.TenantID)
	otherLegacy := legacy
	otherLegacy.scope.Company = b.TenantID
	otherLegacy.scope.ApplicationTenant = otherTrialScope
	initialName, initialVersion := legacy.read(t)
	if initialName != device.Row.Values["name"] || initialVersion != device.Row.Revision {
		t.Fatal("independent native device mapping")
	}
	_, err = (editor.Store{Pool: source}).Create(ctx, token, project, editor.NewRow{Kind: "bacnet", ParentID: device.Row.ID, Values: map[string]string{"fixedText": "Wert", "softwareType": "AI", "softwareNumber": "0"}, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = (planning.Store{Pool: source}).Template(ctx, token, project, planning.TemplateCommand{Action: "capture", Device: device.Row.ID, Name: "Raumfühler", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	second := access.Identity{Issuer: "fixture", Subject: "editor", Email: "editor@example.test"}
	invite, _, err := (access.Store{Pool: source}).Invite(ctx, token, project, second.Email, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (access.Store{Pool: source}).StartSession(ctx, second, access.Digest(invite)); err != nil {
		t.Fatal(err)
	}
	worker := jobs.Store{Pool: source}
	if _, err := worker.Admit(ctx, token, project, jobs.Request{Kind: "export", Operation: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if err := Freeze(ctx, source, tenant, true); !errors.Is(err, ErrActive) {
		t.Fatal("queued work accepted for freeze", err)
	}
	snap, err := (editor.Store{Pool: source}).Snapshot(ctx, token, project)
	if err != nil || !snap.CanWrite {
		t.Fatal("aborted freeze changed permissions", err)
	}
	if ran, err := worker.Next(ctx); !ran || err != nil {
		t.Fatal("worker drain", err)
	}
	legacy.freeze(t, true)
	// Before target writes: reject a mixed package and resume on the source.
	if err = Freeze(ctx, source, tenant, true); err != nil {
		t.Fatal(err)
	}
	first, err := Export(ctx, source, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pay.Simulate(ctx, order.ID, key, billing.FixtureAction{Action: "renew", Operation: rand.Text()}); err == nil {
		t.Fatal("billing renewal crossed migration freeze")
	}
	blocked, err := Export(ctx, source, tenant)
	if err != nil || blocked.Digest != first.Digest {
		t.Fatal("frozen ledger changed", err)
	}
	var corrupt Bundle
	raw, _ := json.Marshal(first)
	if err = json.Unmarshal(raw, &corrupt); err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err = json.Unmarshal(corrupt.Tables["projects"][0], &row); err != nil {
		t.Fatal(err)
	}
	row["tenant_id"] = b.TenantID
	corrupt.Tables["projects"][0], _ = json.Marshal(row)
	corrupt.Digest, _ = checksum(corrupt)
	if err = Import(ctx, target, tenant, corrupt, ""); !errors.Is(err, ErrScope) {
		t.Fatal("mixed package", err)
	}
	if err = Freeze(ctx, source, tenant, false); err != nil {
		t.Fatal(err)
	}
	legacy.freeze(t, false)
	command := editor.Edit{RowID: device.Row.ID, Field: "name", Value: "Freigegeben", ExpectedRevision: device.Row.Revision, OperationID: rand.Text()}
	confirmed, err := (editor.Store{Pool: source}).Save(ctx, token, project, command)
	if err != nil {
		t.Fatal(err)
	}
	sourceChange := legacy.acknowledged(t, source, command.OperationID)
	if err := legacy.save(ctx, sourceChange, false); err != nil {
		t.Fatal("aborted cutover source edit", err)
	}
	legacy.freeze(t, true)
	// Open the target only after matching counts, identities and the frozen digest.
	if err = Freeze(ctx, source, tenant, true); err != nil {
		t.Fatal(err)
	}
	baseline, err := Export(ctx, source, tenant)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the CLinks three-part ownership envelope and historic ID map.
	scope := legacy.scope
	mapped := LegacyExport{Scope: scope, Target: tenant, SourceCounts: map[string]int{}}
	sourceNames := map[string]string{"tenants": "application_tenants", "projects": "infralink_projects", "project_members": "infralink_project_members", "identities": "users", "editor_rows": "infralink_facilities_and_bacnet_objects", "template_versions": "infralink_object_templates", "editor_changes": "infralink_entity_history", "company_subscriptions": "company_package_subscriptions"}
	var nativeCount int
	if err := legacy.pool.QueryRow(ctx, "SELECT count(*) FROM infralink_facilities WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3 AND kind='field_device'", legacy.scope.Application, legacy.scope.ApplicationTenant, legacy.scope.Company).Scan(&nativeCount); err != nil || nativeCount != 1 {
		t.Fatal("source count", err)
	}
	mapped.SourceCounts["infralink_facilities"] = nativeCount
	for table, rows := range baseline.Tables {
		source := sourceNames[table]
		if source == "" {
			source = "mapped_" + table
		}
		mapped.SourceCounts[source] = len(rows)
		for i, r := range rows {
			sourceName, key := source, fmt.Sprint(i+1)
			if table == "editor_rows" {
				var src map[string]any
				if err := json.Unmarshal(r, &src); err != nil {
					t.Fatal(err)
				}
				if src["id"] == legacy.device {
					sourceName, key = "infralink_facilities", legacy.device
					mapped.SourceCounts[source]--
					name, revision := legacy.read(t)
					src["fields"].(map[string]any)["name"] = name
					src["revision"] = revision
					r, err = json.Marshal(src)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			mapped.Mappings = append(mapped.Mappings, Mapping{scope, sourceName, key, table, r})
		}
	}
	normalized, err := NormalizeLegacy(mapped, scope, tenant)
	if err != nil || normalized.Digest != baseline.Digest {
		t.Fatal("legacy controls", err)
	}
	badScope := mapped.Mappings[0].Scope
	mapped.Mappings[0].Scope.Company = "other"
	if _, err = NormalizeLegacy(mapped, scope, tenant); !errors.Is(err, ErrScope) {
		t.Fatal("legacy company mix")
	}
	mapped.Mappings[0].Scope = badScope
	wrong := mapped
	wrong.Scope.Application = "other_app"
	wrong.Mappings = append([]Mapping(nil), mapped.Mappings...)
	for i := range wrong.Mappings {
		wrong.Mappings[i].Scope = wrong.Scope
	}
	if _, err := NormalizeLegacy(wrong, scope, tenant); !errors.Is(err, ErrScope) {
		t.Fatal("wrong application accepted", err)
	}
	baseline = normalized
	for range 2 {
		if err = Import(ctx, target, tenant, baseline, ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(baseline.Tables["template_versions"]) != 1 || len(baseline.Tables["edit_seats"]) != 2 || len(baseline.Tables["billing_invoices"]) != 1 {
		t.Fatal("baseline lost agreement", baseline.Counts())
	}
	if err = Freeze(ctx, target, tenant, false); err != nil {
		t.Fatal(err)
	}
	if err = Import(ctx, target, tenant, baseline, ""); !errors.Is(err, ErrChanged) {
		t.Fatal("thawed retry", err)
	}
	who.Email = "changed-owner@example.test"
	paidSession, _ := login(target, who)
	guest, _ := login(target, second)
	if _, err = (editor.Store{Pool: target}).Snapshot(ctx, guest, project); err != nil {
		t.Fatal(err)
	}
	// This target-only edit must survive the switch back. The other company remains writable.
	patch := editor.Edit{RowID: device.Row.ID, Field: "name", Value: "Änderung im Ziel", ExpectedRevision: confirmed.Row.Revision, OperationID: rand.Text()}
	if _, err = (editor.Store{Pool: source}).Save(ctx, token, project, patch); !errors.Is(err, access.ErrDenied) {
		t.Fatal("frozen source still writable", err)
	}
	after, err := (editor.Store{Pool: target}).Save(ctx, paidSession, project, patch)
	if err != nil {
		t.Fatal(err)
	}
	otherSnap, err := (editor.Store{Pool: source}).Snapshot(ctx, otherToken, b.ProjectID)
	if err != nil || !otherSnap.CanWrite {
		t.Fatal("other company blocked")
	}
	if _, err = (editor.Store{Pool: source}).Create(ctx, otherToken, b.ProjectID, editor.NewRow{Kind: "device", Values: map[string]string{"designation": "T02", "name": "Other"}, OperationID: rand.Text()}); err != nil {
		t.Fatal("other company write", err)
	}
	if err = Freeze(ctx, target, tenant, true); err != nil {
		t.Fatal(err)
	}
	recovery, err := Export(ctx, target, tenant)
	if err != nil {
		t.Fatal(err)
	}
	targetChange := legacy.acknowledged(t, target, patch.OperationID)
	if err := legacy.save(ctx, targetChange, false); !errors.Is(err, ErrActive) {
		t.Fatal("legacy write crossed freeze", err)
	}
	otherChange := targetChange
	otherChange.before = "Temperatur"
	otherChange.after = "Andere Firma"
	otherChange.previous = 1
	if err := otherLegacy.save(ctx, otherChange, false); err != nil {
		t.Fatal("other company source edit", err)
	}
	if err = Import(ctx, source, tenant, recovery, "incorrect-baseline"); !errors.Is(err, ErrChanged) {
		t.Fatal("unverified rollback", err)
	}
	if err = Import(ctx, source, tenant, recovery, baseline.Digest); err != nil {
		t.Fatal(err)
	}
	if err := legacy.save(ctx, targetChange, true); err != nil {
		t.Fatal("legacy return", err)
	}
	legacy.compareReturn(t, targetChange, otherLegacy)
	returned, err := Export(ctx, source, tenant)
	if err != nil || returned.Digest != recovery.Digest || len(returned.Tables["billing_invoices"]) != 1 {
		t.Fatal("return checks", err)
	}
	legacy.freeze(t, false)
	if err = Freeze(ctx, source, tenant, false); err != nil {
		t.Fatal(err)
	}
	if _, err = (access.Store{Pool: source}).Workspace(ctx, token); err == nil {
		t.Fatal("old session survived replacement")
	}
	if _, err = (access.Store{Pool: source}).Workspace(ctx, otherToken); err != nil {
		t.Fatal("unrelated session revoked", err)
	}
	token, _ = login(source, who)
	restored, err := (editor.Store{Pool: source}).Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range restored.Rows {
		if r.ID == after.Row.ID && r.Revision == after.Row.Revision && r.Values["name"] == patch.Value {
			found = true
		}
	}
	if !found {
		t.Fatal("acknowledged new edit missing after return")
	}
}

func TestCanonicalRecord(t *testing.T) {
	a, err := canonicalRecord([]byte(`{"z":{"a":9007199254740993,"b":1},"a":[2,1]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := canonicalRecord([]byte(`{"a":[2,1],"z":{"b":1,"a":9007199254740993}}`))
	if err != nil || string(a) != string(b) || !strings.Contains(string(a), "9007199254740993") {
		t.Fatal("canonical rows differ", err)
	}
}
