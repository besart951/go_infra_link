package planning

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestAlarmRulesRoundTripAndCompatibleHistoryRestore(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	users := access.Store{Pool: pool}
	store := Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	uid := rand.Text()
	token, err := users.StartSession(ctx, access.Identity{Issuer: "alarm-restore", Subject: uid, Email: uid + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	project := ws.ProjectID
	change := func(c Change) Result {
		t.Helper()
		c.Operation = rand.Text()
		out, err := store.Change(ctx, token, project, c)
		if err != nil {
			t.Fatalf("%s %s: %v", c.Action, c.Name, err)
		}
		return out
	}
	catalog := func(kind, name string, metadata alarms.Metadata) Result {
		t.Helper()
		return change(Change{Action: "catalog.create", Kind: kind, Name: name, Metadata: &metadata})
	}

	originalUnit := catalog("unit", "Einheit Typ", alarms.Metadata{Symbol: "K"})
	alternate := catalog("unit", "Einheit Definition", alarms.Metadata{Symbol: "K"})
	firstField := catalog("alarm_field", "Messgrenze", alarms.Metadata{Type: "integer"})
	secondField := catalog("alarm_field", "Wert Typ", alarms.Metadata{Type: "integer"})
	limit := `{"max":9007199254740993}`
	defaultText := "2"
	kind := catalog("alarm_type", "Typ", alarms.Metadata{Fields: []alarms.Field{
		{ID: firstField.ID, Key: "limit", Unit: originalUnit.ID, ValidationJSON: &limit, Default: "1"},
		{ID: secondField.ID, Key: "other", Unit: originalUnit.ID, Default: "1"},
	}})
	definition := catalog("alarm_definition", "Definition", alarms.Metadata{Inherit: true, TypeRevision: 1, AlarmType: kind.ID, Overrides: []alarms.Override{
		{ID: firstField.ID, Unit: &alternate.ID, Default: &defaultText, ValidationJSON: &limit},
	}})
	lookup := func(wire bool, id string) Entry {
		t.Helper()
		read := store.State
		if wire {
			read = store.stateForBrowser
		}
		state, err := read(ctx, token, project)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range state.Catalog {
			if entry.ID == id {
				return entry
			}
		}
		t.Fatal("entry missing", id)
		return Entry{}
	}
	def := lookup(true, definition.ID)
	if field := def.Metadata.Fields[0]; field.ValidationJSON == nil || !strings.Contains(*field.ValidationJSON, "9007199254740993") {
		t.Fatal("rule tokens rounded in catalogue state")
	}
	if override := def.Metadata.Overrides[0]; override.ValidationJSON == nil || !strings.Contains(*override.ValidationJSON, "9007199254740993") {
		t.Fatal("rule tokens rounded in definition override")
	}
	if stored := lookup(false, definition.ID); stored.Metadata.Fields[0].ValidationJSON != nil || stored.Metadata.Overrides[0].ValidationJSON != nil {
		t.Fatal("transport-only rule representation was persisted")
	}

	snap, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	var object editor.Row
	for _, row := range snap.Rows {
		if row.Kind == "bacnet" {
			object = row
			break
		}
	}
	if object.ID == "" {
		t.Fatal("demo point missing")
	}
	binding, _ := json.Marshal(alarms.Binding{DefinitionID: definition.ID, Revision: 1, Values: map[string]string{firstField.ID: "9007199254740993"}})
	saved, err := ed.Save(ctx, token, project, editor.Edit{RowID: object.ID, Field: "alarm", Value: string(binding), ExpectedRevision: object.Revision, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}

	renamed := change(Change{Action: "catalog.update", ID: alternate.ID, Name: "Einheit Definition umbenannt", Revision: 1, Metadata: &alarms.Metadata{Symbol: "K"}})
	if renamed.Revision != 2 || lookup(false, kind.ID).Revision != 1 || lookup(false, definition.ID).Revision != 2 {
		t.Fatal("override-specific unit rename failed to advance only the definition")
	}
	change(Change{Action: "catalog.update", ID: originalUnit.ID, Name: "Einheit Typ umbenannt", Revision: 1, Metadata: &alarms.Metadata{Symbol: "K"}})
	if lookup(false, kind.ID).Revision != 2 || lookup(false, definition.ID).Revision != 3 {
		t.Fatal("shared unit rename must advance the definition exactly once")
	}
	latest, err := ed.Save(ctx, token, project, editor.Edit{RowID: object.ID, Field: "fixedText", Value: "Zwischenstand", ExpectedRevision: saved.Row.Revision, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := store.Restore(ctx, token, project, Restoration{Entry: "e/" + strconv.FormatInt(saved.Cursor, 10), Revision: latest.Row.Revision, Operation: rand.Text()})
	if err != nil || restored.Revision != latest.Row.Revision+1 {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	snap, err = ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range snap.Rows {
		if row.ID != object.ID {
			continue
		}
		var alarm alarms.Binding
		if json.Unmarshal([]byte(row.Values["alarm"]), &alarm) != nil || alarm.Revision != 3 || alarm.Values[firstField.ID] != "9007199254740993" ||
			alarm.Sources[firstField.ID] != "user" || row.Values["fixedText"] != object.Values["fixedText"] {
			t.Fatalf("restored value or provenance differs: %+v", row)
		}
		return
	}
	t.Fatal("restored row missing")
}
