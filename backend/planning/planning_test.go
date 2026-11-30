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

func TestStructureTemplatesAndRestore(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	accounts := access.Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	login := func() (string, access.Workspace) {
		t.Helper()
		id := rand.Text()
		tok, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := accounts.Workspace(ctx, tok)
		if err != nil {
			t.Fatal(err)
		}
		return tok, ws
	}
	owner, ws := login()
	foreign, other := login()
	project := ws.ProjectID
	change := func(c Change) Result {
		t.Helper()
		c.Operation = rand.Text()
		r, err := store.Change(ctx, owner, project, c)
		if err != nil {
			t.Fatalf("%s: %v", c.Action, err)
		}
		return r
	}
	node := func(kind, parent, name string) Result {
		c := Change{Action: "node.create", Kind: kind, Parent: parent, Name: name}
		if kind == "building" {
			c.Details = &StructureDetails{Code: "WERK", BuildingGroup: 1}
		}
		return change(c)
	}
	building := node("building", "", "Werkhof")
	first := node("cabinet", building.ID, "Nord")
	second := node("cabinet", building.ID, "Süd")
	controller := node("controller", first.ID, "SPS 01")
	systemType := change(Change{Action: "catalog.create", Kind: "system_type", Name: "Lüftungstyp", Code: "LUF", NumberMin: 1, NumberMax: 5})
	system := change(Change{Action: "node.create", Kind: "system", Parent: controller.ID, Name: "Lüftung", Details: &StructureDetails{}, SystemType: systemType.ID})
	another := change(Change{Action: "project.create", Name: "Sanierung"})
	linked := change(Change{Action: "node.link", ID: controller.ID, Project: another.ID, Revision: controller.Revision})
	moved := change(Change{Action: "node.update", ID: controller.ID, Parent: second.ID, Name: "SPS 02", Address: "192.0.2.10", Revision: linked.Revision})
	state, err := store.State(ctx, owner, another.ID)
	if err != nil || len(state.Nodes) != 2 {
		t.Fatalf("linked subtree: %v %+v", err, state.Nodes)
	}
	if _, err = store.Change(ctx, foreign, other.ProjectID, Change{Operation: rand.Text(), Action: "node.update", ID: moved.ID, Name: "fremd", Revision: moved.Revision}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign facility")
	}
	// An editor in just the source project cannot alter a shared controller.
	guestID := rand.Text()
	guestEmail := guestID + "@example.test"
	invite, _, err := accounts.Invite(ctx, owner, project, guestEmail, "editor")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: guestID, Email: guestEmail}, access.Digest(invite))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Change(ctx, guest, project, Change{Operation: rand.Text(), Action: "node.update", ID: moved.ID, Revision: moved.Revision, Parent: second.ID, Name: "Fremde Änderung"}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("shared destination write", err)
	}
	sourceHistory, err := store.History(ctx, guest, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range sourceHistory {
		if strings.Contains(string(h.After), another.ID) || strings.Contains(string(h.Before), another.ID) {
			t.Fatal("private destination ID in history")
		}
	}
	destinationHistory, err := store.History(ctx, owner, another.ID)
	if err != nil {
		t.Fatal(err)
	}
	recorded := false
	for _, h := range destinationHistory {
		if h.Entity == moved.ID && h.Action == "node.update" {
			recorded = true
		}
	}
	if !recorded {
		t.Fatal("missing destination history")
	}
	var used InUse
	if _, err = store.Change(ctx, owner, project, Change{Operation: rand.Text(), Action: "node.delete", ID: moved.ID, Revision: moved.Revision}); !errors.As(err, &used) || used.Count != 1 {
		t.Fatal("children not identified", err)
	}
	cat := func(kind, name, parent, notification string) Result {
		return change(Change{Action: "catalog.create", Kind: kind, Name: name, Parent: parent, Notification: notification})
	}
	part := cat("system_part", "Luft", "", "")
	typ := cat("device_type", "Fühler", part.ID, "")
	field := cat("alarm_field", "Störung", "", "")
	class := cat("notification_class", "Betrieb", "", "")
	alarm := cat("alarm_definition", "Übertemperatur", field.ID, class.ID)
	snap, err := ed.Snapshot(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	var device, child editor.Row
	for _, r := range snap.Rows {
		if r.Kind == "bacnet" {
			child = r
		}
	}
	for _, r := range snap.Rows {
		if r.ID == child.ParentID {
			device = r
		}
	}
	adjusted := change(Change{Action: "device.assign", ID: device.ID, Parent: system.ID, Type: typ.ID, Alarm: alarm.ID, Revision: 1})
	if _, err = store.Change(ctx, owner, project, Change{Operation: rand.Text(), Action: "catalog.delete", ID: alarm.ID, Revision: 1}); !errors.As(err, &used) || used.Count != 1 {
		t.Fatal("usage missing", err)
	}
	capture := TemplateCommand{Action: "capture", Device: device.ID, Name: "Temperatursensor", Operation: rand.Text()}
	tpl, err := store.Template(ctx, owner, project, capture)
	if err != nil {
		t.Fatal(err)
	}
	changeCell := func(row editor.Row, field, value string) editor.Change {
		t.Helper()
		res, err := ed.Save(ctx, owner, project, editor.Edit{RowID: row.ID, Field: field, Value: value, ExpectedRevision: row.Revision, OperationID: rand.Text()})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	v1 := changeCell(child, "fixedText", "Zuluft")
	v2 := changeCell(v1.Row, "fixedText", "Abluft")
	capture.Template = tpl.ID
	capture.Version = 1
	capture.Operation = rand.Text()
	if _, err = store.Template(ctx, owner, project, capture); err != nil {
		t.Fatal(err)
	}
	apply := TemplateCommand{Action: "apply", Template: tpl.ID, Version: 1, Name: "T04", Operation: rand.Text()}
	applied, err := store.Template(ctx, owner, project, apply)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := store.Template(ctx, owner, project, apply); err != nil || again.ID != applied.ID {
		t.Fatal("replayed template", err)
	}
	var version, count int
	if err = pool.QueryRow(ctx, "SELECT version FROM template_origins WHERE tenant_id=$1 AND project_id=$2 AND device_id=$3", ws.TenantID, project, applied.ID).Scan(&version); err != nil || version != 1 {
		t.Fatal("template origin", err)
	}
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND parent_id=$3 AND fields->>'fixedText'='Raumtemperatur'", ws.TenantID, project, applied.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal("duplicate label references", err, count)
	}
	history, err := store.History(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	var restoreCell, restoreFacility string
	for _, h := range history {
		if h.Entity == child.ID && h.Revision == v1.Row.Revision {
			restoreCell = h.ID
		}
		if h.Entity == controller.ID && h.Action == "node.create" {
			restoreFacility = h.ID
		}
	}
	if restoreCell == "" || restoreFacility == "" {
		t.Fatal("missing history entries")
	}
	if _, err = store.Restore(ctx, owner, project, Restoration{restoreCell, 1, rand.Text()}); err == nil {
		t.Fatal("stale restore succeeded")
	}
	restored, err := store.Restore(ctx, owner, project, Restoration{restoreCell, v2.Row.Revision, rand.Text()})
	if err != nil || restored.Revision != v2.Row.Revision+1 {
		t.Fatal("cell restore", err)
	}
	restored, err = store.Restore(ctx, owner, project, Restoration{restoreFacility, moved.Revision, rand.Text()})
	if err != nil || restored.Revision != moved.Revision+1 {
		t.Fatal("facility restore", err)
	}
	state, err = store.State(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	var copied bool
	for _, a := range state.Assignments {
		if a.Device == applied.ID && a.System == system.ID && a.Alarm == alarm.ID && a.Type == typ.ID {
			copied = true
		}
	}
	change(Change{Action: "device.assign", ID: device.ID, Revision: adjusted.Revision})
	change(Change{Action: "device.assign", ID: applied.ID, Revision: 1})
	if _, err = store.Change(ctx, owner, project, Change{Operation: rand.Text(), Action: "catalog.delete", ID: alarm.ID, Revision: 1}); !errors.As(err, &used) {
		t.Fatal("template version lost reference", err)
	}
	if !copied {
		t.Fatal("template lost reference mapping")
	}
}
