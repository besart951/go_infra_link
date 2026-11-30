package planning

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestSharedDeviceHasOneRevisionAndFilteredAncestors(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	planning := Store{pool}
	ed := editor.Store{Pool: pool}
	newIdentity := func() access.Identity {
		id := rand.Text()
		return access.Identity{Issuer: "shared", Subject: id, Email: id + "@example.test"}
	}
	owner, err := accounts.StartSession(ctx, newIdentity(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	first := ws.ProjectID
	second, err := planning.Change(ctx, owner, first, Change{Action: "project.create", Name: "Zweiter Bauabschnitt", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := ed.Snapshot(ctx, owner, first)
	if err != nil {
		t.Fatal(err)
	}
	var device, child editor.Row
	for _, r := range initial.Rows {
		if r.Values["designation"] == "T01" {
			device = r
		}
	}
	for _, r := range initial.Rows {
		if r.ParentID == device.ID {
			child = r
			break
		}
	}
	if device.ID == "" || child.ID == "" {
		t.Fatal("demo fixture incomplete")
	}
	link := Change{Action: "device.link", ID: device.ID, Project: second.ID, Revision: device.Revision, Operation: rand.Text()}
	linked, err := planning.DeviceLink(ctx, owner, first, link)
	if err != nil {
		t.Fatal(err)
	}
	who := newIdentity()
	secret, _, err := accounts.Invite(ctx, owner, second.ID, who.Email, "editor")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := accounts.StartSession(ctx, who, access.Digest(secret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ed.Snapshot(ctx, guest, first); !errors.Is(err, access.ErrDenied) {
		t.Fatal("source project exposed", err)
	}
	visible, err := planning.State(ctx, guest, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(visible.Nodes) != 0 || len(visible.Assignments) != 1 || visible.Assignments[0].System != "" || len(visible.DeviceLinks) != 1 || visible.DeviceLinks[0].Project != second.ID {
		t.Fatalf("ancestor or source project exposed: %+v", visible)
	}
	edit := editor.Edit{RowID: child.ID, Field: "fixedText", Value: "Temperatur gemeinsam", ExpectedRevision: child.Revision, OperationID: rand.Text()}
	saved, err := ed.Save(ctx, guest, second.ID, edit)
	if err != nil {
		t.Fatal(err)
	}
	after, err := ed.Snapshot(ctx, owner, first)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range after.Rows {
		if row.ID == child.ID {
			found = row.Revision == saved.Row.Revision && row.Values["fixedText"] == edit.Value
		}
	}
	if !found || after.Cursor <= initial.Cursor {
		t.Fatal("peer did not see the canonical revision")
	}
	var conflict editor.Conflict
	edit.OperationID = rand.Text()
	if _, err := ed.Save(ctx, owner, first, edit); !errors.As(err, &conflict) {
		t.Fatal("stale cross-project edit", err)
	}
	link.Action = "device.unlink"
	link.Revision = linked.Revision
	link.Operation = rand.Text()
	unlinked, err := planning.DeviceLink(ctx, owner, second.ID, link)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := planning.DeviceLink(ctx, owner, second.ID, link)
	if err != nil || replay != unlinked {
		t.Fatalf("exact unlink replay after loss of visibility: %+v %v", replay, err)
	}
	altered := link
	altered.Action = "device.link"
	if _, err := planning.DeviceLink(ctx, owner, second.ID, altered); !errors.Is(err, ErrConflict) {
		t.Fatalf("same operation with different payload: %v", err)
	}
	if _, err := ed.Save(ctx, guest, second.ID, edit); !errors.Is(err, access.ErrDenied) {
		t.Fatal("write after detach", err)
	}
	remaining, err := ed.Snapshot(ctx, guest, second.ID)
	if err != nil || len(remaining.Rows) != 0 {
		t.Fatal("detached row remains", err)
	}
	history, err := planning.History(ctx, guest, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range history {
		if event.Entity == child.ID {
			t.Fatal("detached child history exposed")
		}
	}
}

func TestSharedAssignmentInvalidatesOwnProjectAndMasksPrivateSystemHistory(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	planning := Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	id := rand.Text()
	owner, err := accounts.StartSession(ctx, access.Identity{Issuer: "shared", Subject: id, Email: id + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	source := ws.ProjectID
	mutate := func(project string, c Change) Result {
		t.Helper()
		c.Operation = rand.Text()
		result, err := planning.Change(ctx, owner, project, c)
		if err != nil {
			t.Fatalf("%s: %v", c.Action, err)
		}
		return result
	}
	target := mutate(source, Change{Action: "project.create", Name: "Bauabschnitt Anschlüsse"}).ID
	state, err := planning.State(ctx, owner, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Assignments) != 1 || len(state.Catalog) != 1 {
		t.Fatal("incomplete demo")
	}
	assignment := state.Assignments[0]
	original := assignment.System
	for _, node := range state.Nodes {
		if node.ID == original {
			mutate(source, Change{Action: "node.link", ID: original, Project: target, Revision: node.Revision})
		}
	}
	building := mutate(target, Change{Action: "node.create", Kind: "building", Name: "Privates Gebäude", Details: &StructureDetails{Code: "PRIV", BuildingGroup: 1}}).ID
	cabinet := mutate(target, Change{Action: "node.create", Kind: "cabinet", Name: "Privater Schrank", Parent: building}).ID
	controller := mutate(target, Change{Action: "node.create", Kind: "controller", Name: "Private Steuerung", Parent: cabinet}).ID
	private := mutate(target, Change{Action: "node.create", Kind: "system", Name: "Privates System", Parent: controller, SystemType: state.Catalog[0].ID, Details: &StructureDetails{}}).ID
	read := func(project string) editor.Snapshot {
		t.Helper()
		snap, err := ed.Snapshot(ctx, owner, project)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	assign := func(project, parent string, revision int64) Result {
		return mutate(project, Change{Action: "device.assign", ID: assignment.Device, Parent: parent, Revision: revision})
	}

	before := read(target)
	chosen := assign(target, private, assignment.Revision)
	if after := read(target); after.Cursor != before.Cursor+1 {
		t.Fatalf("caller stream cursor: %d -> %d", before.Cursor, after.Cursor)
	}
	moved := assign(source, "", chosen.Revision)
	events, err := planning.History(ctx, owner, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if strings.Contains(string(event.Before), private) || strings.Contains(string(event.After), private) {
			t.Fatal("source history exposed a private target system")
		}
	}
	shared := assign(source, original, moved.Revision)
	before = read(target)
	if len(before.Rows) != 3 {
		t.Fatalf("inherited target rows: %+v", before.Rows)
	}
	assign(target, "", shared.Revision)
	after := read(target)
	if len(after.Rows) != 0 || after.Cursor != before.Cursor+1 {
		t.Fatalf("target cannot reconcile its detached inherited device: %+v", after)
	}
	var invalidated bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM editor_invalidations WHERE tenant_id=$1 AND project_id=$2 AND cursor=$3)`, ws.TenantID, target, after.Cursor).Scan(&invalidated); err != nil || !invalidated {
		t.Fatalf("caller did not get a reconnect position: %v", err)
	}
}
