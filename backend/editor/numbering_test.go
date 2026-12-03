package editor_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestApparatNumberScopeAndAtomicSwap(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	plan := planning.Store{Pool: pool}
	store := editor.Store{Pool: pool}
	subject := rand.Text()
	owner, err := accounts.StartSession(ctx, access.Identity{Issuer: "apparat", Subject: subject, Email: subject + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	work, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	project := work.ProjectID
	state, err := plan.State(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	var system, controller, systemType string
	var systemRevision int64
	for _, item := range state.Nodes {
		if item.Kind == "system" {
			system, controller, systemType, systemRevision = item.ID, item.Parent, item.SystemType, item.Revision
			break
		}
	}
	if system == "" {
		t.Fatal("system fixture missing")
	}
	catalog := func(kind, name, parent string) string {
		t.Helper()
		r, err := plan.Change(ctx, owner, project, planning.Change{Action: "catalog.create", Kind: kind, Name: name, Parent: parent, Operation: rand.Text()})
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	part := catalog("system_part", "Abgang", "")
	typ := catalog("device_type", "Stellglied", part)
	otherPart := catalog("system_part", "Zuleitung", "")
	secondSystem, err := plan.Change(ctx, owner, project, planning.Change{Action: "node.create", Kind: "system", Name: "Heizkreis", Parent: controller,
		SystemType: systemType, Details: &planning.StructureDetails{}, Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	values := func(name, number, part string) map[string]string {
		return map[string]string{"name": name, "designation": name, "number": number, "systemPartId": part, "apparatId": typ}
	}
	input := func(fields map[string]string, system string) editor.NewRow {
		return editor.NewRow{Kind: "device", Values: fields, SystemID: system, OperationID: rand.Text()}
	}
	mustCreate := func(in editor.NewRow) editor.Change {
		t.Helper()
		row, err := store.Create(ctx, owner, project, in)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	invalid := func(err error, field string) {
		t.Helper()
		var problem editor.Invalid
		if !errors.As(err, &problem) || problem.Field != field {
			t.Fatalf("want invalid %s, got %v", field, err)
		}
	}

	firstRequest := input(values("A01", "1", part), system)
	first := mustCreate(firstRequest)
	if retry := mustCreate(firstRequest); retry.Row.ID != first.Row.ID {
		t.Fatal("create receipt did not resolve canonical device ID")
	}
	alternate := firstRequest
	alternate.SystemID = secondSystem.ID
	if _, err = store.Create(ctx, owner, project, alternate); !errors.Is(err, editor.ErrOperation) {
		t.Fatalf("changed system cannot replay create: %v", err)
	}
	_, err = store.Create(ctx, owner, project, input(values("Duplikat", "1", part), system))
	invalid(err, "number")
	_, err = store.Create(ctx, owner, project, input(values("Falscher Typ", "3", otherPart), system))
	invalid(err, "apparatId")
	other := mustCreate(input(values("B01", "1", part), secondSystem.ID))
	_, err = plan.Change(ctx, owner, project, planning.Change{Action: "device.assign", ID: other.Row.ID, Parent: system, Revision: 1, Operation: rand.Text()})
	invalid(err, "number")

	second := mustCreate(input(values("A02", "2", part), system))
	_, err = store.Save(ctx, owner, project, editor.Edit{RowID: first.Row.ID, Field: "number", Value: "2", ExpectedRevision: 1, OperationID: rand.Text()})
	invalid(err, "number")
	batch := editor.Batch{OperationID: "a0000000-0000-4000-8000-000000000001", Rows: []editor.RowDraft{
		{ID: first.Row.ID, ExpectedRevision: 1, Values: map[string]string{"number": "2"}},
		{ID: second.Row.ID, ExpectedRevision: 1, Values: map[string]string{"number": "1"}},
	}}
	swapped, err := store.SaveBatch(ctx, owner, project, batch)
	if err != nil || len(swapped.Changes) != 2 || swapped.Changes[0].Row.Values["number"] != "2" || swapped.Changes[1].Row.Values["number"] != "1" {
		t.Fatalf("atomic swap: %v %+v", err, swapped)
	}
	batch.OperationID = "a0000000-0000-4000-8000-000000000002"
	batch.Rows[0].ExpectedRevision = 2
	batch.Rows[1].ExpectedRevision = 2
	batch.Rows[0].Values["number"] = "3"
	batch.Rows[1].Values["number"] = "3"
	_, err = store.SaveBatch(ctx, owner, project, batch)
	invalid(err, "number")
	stored, err := store.Snapshot(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range stored.Rows {
		if (row.ID == first.Row.ID && row.Values["number"] != "2") || (row.ID == second.Row.ID && row.Values["number"] != "1") {
			t.Fatal("invalid batch partially committed")
		}
	}

	// Numbers 1 and 2 are taken in the first system; the next free ones fill from 3.
	free, err := store.FreeNumbers(ctx, owner, project, system, part, typ, 1, 3)
	if err != nil || len(free) != 3 || free[0] != 3 || free[1] != 4 || free[2] != 5 {
		t.Fatal("free numbers", free, err)
	}
	if free, err = store.FreeNumbers(ctx, owner, project, secondSystem.ID, part, typ, 1, 2); err != nil || free[0] != 2 {
		t.Fatal("free numbers depend on the system", free, err)
	}
	if free, err = store.FreeNumbers(ctx, owner, project, system, part, typ, 98, 5); err != nil || len(free) != 2 {
		t.Fatal("range end", free, err)
	}
	stranger, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: rand.Text(), Email: rand.Text() + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.FreeNumbers(ctx, stranger, project, system, part, typ, 1, 3); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign session read free numbers", err)
	}

	peer, err := plan.Change(ctx, owner, project, planning.Change{Action: "project.create", Name: "Gemeinsame Anlage", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = plan.Change(ctx, owner, project, planning.Change{Action: "node.link", ID: system, Project: peer.ID, Revision: systemRevision, Operation: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Create(ctx, owner, peer.ID, input(values("Fremdes Projekt", "2", part), system)); err == nil {
		t.Fatal("peer project occupied the same canonical slot")
	}
	invalid(err, "number")

	results := make(chan error, 2)
	requests := []struct {
		project string
		input   editor.NewRow
	}{
		{project, input(values("Parallel A", "7", part), system)},
		{peer.ID, input(values("Parallel B", "7", part), system)},
	}
	for _, request := range requests {
		go func() {
			_, err := store.Create(ctx, owner, request.project, request.input)
			results <- err
		}()
	}
	successes := 0
	for range requests {
		if err := <-results; err != nil {
			invalid(err, "number")
		} else {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("numbering lock allowed %d successful creates", successes)
	}

	// Historical zero padding still occupies its canonical slot. An unrelated
	// save on the original row must not rewrite its imported representation.
	if _, err = pool.Exec(ctx, `UPDATE editor_rows SET fields=jsonb_set(fields,'{number}','"01"') WHERE tenant_id=$1 AND id=$2`, work.TenantID, second.Row.ID); err != nil {
		t.Fatal(err)
	}
	_, err = store.Create(ctx, owner, project, input(values("Historisches Duplikat", "1", part), system))
	invalid(err, "number")
	changed, err := store.Save(ctx, owner, project, editor.Edit{RowID: second.Row.ID, Field: "description", Value: "Bestand", ExpectedRevision: 2, OperationID: rand.Text()})
	if err != nil || changed.Row.Values["number"] != "01" {
		t.Fatalf("unrelated edit changed historical number: %v %+v", err, changed)
	}
}
