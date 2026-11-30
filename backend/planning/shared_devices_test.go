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
	if _, err := planning.DeviceLink(ctx, owner, first, link); err != nil {
		t.Fatal(err)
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
