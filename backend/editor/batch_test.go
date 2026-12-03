package editor

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestEditorBatchAddressSwapRollbackAndReplay(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	accounts := access.Store{Pool: pool}
	token, ws := editorTestSession(t, accounts)
	initial, err := s.Snapshot(ctx, token, ws.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	batch := Batch{OperationID: "00000000-0000-4000-8000-000000000001", Creates: []NewDraft{
		{DraftID: "draft-00000000-0000-4000-8000-000000000002", Kind: "device", Values: map[string]string{"designation": "T-91A", "name": "Testgerät", "power": "2.5"}},
		{DraftID: "draft-00000000-0000-4000-8000-000000000003", Kind: "bacnet", ParentID: "draft-00000000-0000-4000-8000-000000000002",
			Values: map[string]string{"fixedText": "Messwert", "softwareType": "AI", "softwareNumber": "2", "softwareReferenceId": "draft-00000000-0000-4000-8000-000000000004"}},
		{DraftID: "draft-00000000-0000-4000-8000-000000000004", Kind: "bacnet", ParentID: "draft-00000000-0000-4000-8000-000000000002",
			Values: map[string]string{"fixedText": "Messwert", "softwareType": "AI", "softwareNumber": "3"}},
	}}
	created, err := s.SaveBatch(ctx, token, ws.ProjectID, batch)
	if err != nil || len(created.Changes) != 3 {
		t.Fatalf("batch create: %+v, %v", created, err)
	}
	device, first, second := created.Changes[0].Row, created.Changes[1].Row, created.Changes[2].Row
	if first.Values["softwareReferenceId"] != second.ID {
		t.Fatal("forward reference was not linked")
	}
	page, err := s.readDevicePage(ctx, token, ws.ProjectID, device.ID, "", "", "", 0, false)
	if err != nil || len(page.References) != 1 || page.References[0].ID != second.ID {
		t.Fatalf("referenced label for reconciled child: %+v, %v", page.References, err)
	}
	replay, err := s.SaveBatch(ctx, token, ws.ProjectID, batch)
	if err != nil || len(replay.Changes) != 0 || !maps.Equal(replay.CreatedIDs, created.CreatedIDs) {
		t.Fatalf("replay: %+v, %v", replay, err)
	}
	batch.Creates[0].Values["name"] = "Anderer Name"
	if _, err = s.SaveBatch(ctx, token, ws.ProjectID, batch); !errors.Is(err, ErrOperation) {
		t.Fatal("changed payload reused ID", err)
	}

	swap := Batch{OperationID: "00000000-0000-4000-8000-000000000005", Rows: []RowDraft{
		{ID: first.ID, ExpectedRevision: first.Revision, Values: map[string]string{"softwareNumber": "3"}},
		{ID: second.ID, ExpectedRevision: second.Revision, Values: map[string]string{"softwareNumber": "2"}},
	}}
	result, err := s.SaveBatch(ctx, token, ws.ProjectID, swap)
	if err != nil || len(result.Changes) != 2 {
		t.Fatalf("address swap: %+v, %v", result, err)
	}
	first, second = result.Changes[0].Row, result.Changes[1].Row

	bad := Batch{OperationID: "00000000-0000-4000-8000-000000000006", Rows: []RowDraft{
		{ID: device.ID, ExpectedRevision: device.Revision, Values: map[string]string{"name": "Nicht gespeichert"}},
		{ID: first.ID, ExpectedRevision: first.Revision, Values: map[string]string{"softwareNumber": "2"}},
	}}
	var invalid Invalid
	if _, err = s.SaveBatch(ctx, token, ws.ProjectID, bad); !errors.As(err, &invalid) || invalid.Field != "softwareNumber" {
		t.Fatal("duplicate address accepted", err)
	}
	loaded, err := s.retainRows(ctx, token, ws.ProjectID, []string{device.ID})
	if err != nil || len(loaded) != 1 || loaded[0].Values["name"] != "Testgerät" || loaded[0].Revision != device.Revision {
		t.Fatalf("partial mutation: %+v, %v", loaded, err)
	}

	var fail BatchError
	blocked := Batch{OperationID: "00000000-0000-4000-8000-000000000007", Rows: []RowDraft{{ID: second.ID, ExpectedRevision: second.Revision, Delete: true}}}
	if _, err = s.SaveBatch(ctx, token, ws.ProjectID, blocked); !errors.As(err, &fail) || fail.ID != second.ID {
		t.Fatal("reference target removed", err)
	}
	blocked.Rows = append(blocked.Rows, RowDraft{ID: first.ID, ExpectedRevision: first.Revision, Delete: true})
	result, err = s.SaveBatch(ctx, token, ws.ProjectID, blocked)
	if err != nil || len(result.Changes) != 2 || result.Changes[0].Row.Values[deletedField] != "true" {
		t.Fatalf("coupled delete: %+v, %v", result, err)
	}
	after, err := s.Snapshot(ctx, token, ws.ProjectID)
	if err != nil || after.Cursor != initial.Cursor+8 || len(after.Rows) != len(initial.Rows)+1 {
		t.Fatalf("journal or row count: %+v, %v", after, err)
	}

	// Deleting the device removes its remaining BACnet objects in the same batch.
	child, err := s.SaveBatch(ctx, token, ws.ProjectID, Batch{OperationID: "00000000-0000-4000-8000-000000000008", Creates: []NewDraft{
		{DraftID: "draft-00000000-0000-4000-8000-000000000009", Kind: "bacnet", ParentID: device.ID, Values: map[string]string{"fixedText": "Rest", "softwareType": "AI", "softwareNumber": "9"}},
	}})
	if err != nil || len(child.Changes) != 1 {
		t.Fatalf("child: %+v, %v", child, err)
	}
	// The child's own delete draft may come after the device; BACnet deletes run first.
	rest := child.Changes[0].Row
	gone, err := s.SaveBatch(ctx, token, ws.ProjectID, Batch{OperationID: "00000000-0000-4000-8000-000000000010", Rows: []RowDraft{
		{ID: device.ID, ExpectedRevision: device.Revision, Delete: true},
		{ID: rest.ID, ExpectedRevision: rest.Revision, Delete: true},
	}})
	if err != nil || len(gone.Changes) != 2 || gone.Changes[1].Row.ID != device.ID || gone.Changes[1].Row.Values[deletedField] != "true" {
		t.Fatalf("device delete: %+v, %v", gone, err)
	}
	final, err := s.Snapshot(ctx, token, ws.ProjectID)
	if err != nil || len(final.Rows) != len(initial.Rows) {
		t.Fatalf("rows after device delete: %d, %v", len(final.Rows), err)
	}
}

func editorTestSession(t *testing.T, accounts access.Store) (string, access.Workspace) {
	t.Helper()
	ctx := context.Background()
	token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: rand.Text(), Email: rand.Text() + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return token, ws
}

func TestEditorDevicePageAndLazyChildren(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	accounts := access.Store{Pool: pool}
	token, ws := editorTestSession(t, accounts)
	other, _ := editorTestSession(t, accounts)
	_, err := pool.Exec(ctx, `INSERT INTO editor_rows(tenant_id,project_id,kind,fields)
        SELECT $1,$2,'device',jsonb_build_object('designation','P-91-'||i,'name','Gerät '||i,'brand','Testfabrikat')
        FROM generate_series(1,101) i`, ws.TenantID, ws.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.readDevicePage(ctx, token, ws.ProjectID, "", "", "P-91-", "", 0, false)
	if err != nil || page.Total != 101 || len(page.Rows) != 100 {
		t.Fatalf("first page: %d of %d, %v", len(page.Rows), page.Total, err)
	}
	if _, present := page.Rows[0].Values["brand"]; present {
		t.Fatal("initial device list included specification fields")
	}
	full, err := s.readDevicePage(ctx, token, ws.ProjectID, "", "", "P-91-", "", 0, true)
	if err != nil || full.Rows[0].Values["brand"] != "Testfabrikat" {
		t.Fatalf("explicit spec read: %v", err)
	}
	tail, err := s.readDevicePage(ctx, token, ws.ProjectID, "", "unassigned", "P-91-", "", 100, false)
	if err != nil || tail.Total != 101 || len(tail.Rows) != 1 || tail.Rows[0].Kind != "device" {
		t.Fatalf("second page: %+v, %v", tail, err)
	}
	parent := tail.Rows[0]
	child, err := s.Create(ctx, token, ws.ProjectID, NewRow{Kind: "bacnet", ParentID: parent.ID, OperationID: rand.Text(),
		Values: map[string]string{"fixedText": "Nur im Kind", "softwareType": "BI", "softwareNumber": "0"}})
	if err != nil {
		t.Fatal(err)
	}
	page, err = s.readDevicePage(ctx, token, ws.ProjectID, "", "", "Nur im Kind", "", 0, false)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].ID != parent.ID {
		t.Fatalf("lazy search result: %+v, %v", page, err)
	}
	children, err := s.readDevicePage(ctx, token, ws.ProjectID, parent.ID, "", "", "", 0, false)
	if err != nil || len(children.Rows) != 1 || children.Rows[0].ID != child.Row.ID {
		t.Fatalf("child details: %+v, %v", children, err)
	}
	if _, err = s.readDevicePage(ctx, other, ws.ProjectID, parent.ID, "", "", "", 0, false); !errors.Is(err, access.ErrDenied) {
		t.Fatal("other tenant read", err)
	}
	retained, err := s.retainRows(ctx, token, ws.ProjectID, []string{child.Row.ID})
	if err != nil || len(retained) != 2 {
		t.Fatalf("child and owning row reconciliation: %+v, %v", retained, err)
	}
}

func TestDeviceSortOrder(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	users := access.Store{Pool: pool}
	token, err := users.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: rand.Text(), Email: rand.Text() + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	asc, err := s.readDevicePage(ctx, token, ws.ProjectID, "", "", "", "designation", 0, false)
	if err != nil || len(asc.Rows) < 2 {
		t.Fatal(asc, err)
	}
	desc, err := s.readDevicePage(ctx, token, ws.ProjectID, "", "", "", "-designation", 0, false)
	if err != nil || desc.Rows[0].ID != asc.Rows[len(asc.Rows)-1].ID {
		t.Fatal("descending order", desc, err)
	}
	if asc.Rows[0].Values["designation"] > asc.Rows[1].Values["designation"] {
		t.Fatal("ascending order", asc.Rows)
	}
	if _, err = s.readDevicePage(ctx, token, ws.ProjectID, "", "", "", "id;DROP", 0, false); !errors.Is(err, access.ErrInput) {
		t.Fatal("unknown sort accepted", err)
	}
}
