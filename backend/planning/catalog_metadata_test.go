package planning

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestAlarmCatalogControlsBACnetAndProtectsReferences(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	users := access.Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	login := func() (string, string) {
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
		return token, ws.ProjectID
	}
	token, project := login()
	change := func(c Change) (Result, error) { c.Operation = rand.Text(); return store.Change(ctx, token, project, c) }
	makeEntry := func(kind, name string, m *alarms.Metadata) Result {
		t.Helper()
		result, err := change(Change{Action: "catalog.create", Kind: kind, Name: name, Metadata: m})
		if err != nil {
			t.Fatal(kind, err)
		}
		return result
	}
	alarmType := makeEntry("alarm_type", "Schutzabschaltung", nil)
	unit := makeEntry("unit", "Temperatur", &alarms.Metadata{Symbol: "°C"})
	temperature := makeEntry("alarm_field", "Grenze", &alarms.Metadata{Type: "number"})
	enabled := makeEntry("alarm_field", "Freigabe", &alarms.Metadata{Type: "boolean"})
	fields := []alarms.Field{{ID: enabled.ID, Required: true, Default: "true"}, {ID: temperature.ID, Required: true, Default: "10.5", Unit: unit.ID}}
	schema := alarms.Metadata{AlarmType: alarmType.ID, Fields: fields}
	definition := makeEntry("alarm_definition", "Frostalarm", &schema)
	var used InUse
	for _, ref := range []Result{alarmType, unit, enabled, temperature} {
		_, err := change(Change{Action: "catalog.delete", ID: ref.ID, Revision: ref.Revision})
		if !errors.As(err, &used) {
			t.Fatal("referenced item deletable", err)
		}
	}
	badSchema := schema
	badSchema.Fields = append([]alarms.Field(nil), fields...)
	badSchema.Fields[0].Default = "on"
	if _, err := change(Change{Action: "catalog.update", ID: definition.ID, Revision: definition.Revision, Name: "Frostalarm", Metadata: &badSchema}); err == nil {
		t.Fatal("invalid default accepted")
	}
	other, otherProject := login()
	_, err := store.Change(ctx, other, otherProject, Change{Operation: rand.Text(), Action: "catalog.create", Kind: "alarm_definition", Name: "Fremd", Metadata: &schema})
	if err == nil {
		t.Fatal("foreign schema accepted")
	}
	state, err := store.State(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range state.Catalog {
		if entry.ID == definition.ID {
			found = len(entry.Metadata.Fields) == 2 && entry.Metadata.Fields[0].ID == enabled.ID && entry.Metadata.Fields[1].Unit == unit.ID
		}
	}
	if !found {
		t.Fatal("ordered fields or unit lost")
	}
	snap, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	var child editor.Row
	for _, row := range snap.Rows {
		if row.Kind == "bacnet" {
			child = row
			break
		}
	}
	write := func(revision int64, v map[string]string) error {
		raw, err := json.Marshal(map[string]any{"definitionId": definition.ID, "revision": revision, "values": v})
		if err != nil {
			t.Fatal(err)
		}
		saved, err := ed.Save(ctx, token, project, editor.Edit{RowID: child.ID, ExpectedRevision: child.Revision, Field: "alarm", Value: string(raw), OperationID: rand.Text()})
		if err == nil {
			child = saved.Row
		}
		return err
	}
	for _, bad := range []map[string]string{{enabled.ID: "true"}, {enabled.ID: "true", temperature.ID: "abc"}, {enabled.ID: "true", temperature.ID: "5", unit.ID: "unbekannt"}} {
		if err := write(1, bad); err == nil {
			t.Fatal("invalid alarm value accepted")
		}
	}
	value := map[string]string{enabled.ID: "false", temperature.ID: "-1.25"}
	if err = write(1, value); err != nil {
		t.Fatal(err)
	}
	if _, err = change(Change{Action: "catalog.delete", ID: definition.ID, Revision: definition.Revision}); !errors.As(err, &used) {
		t.Fatal("active BACnet alarm deletable", err)
	}
	next, err := change(Change{Action: "catalog.update", ID: definition.ID, Revision: definition.Revision, Name: "Frostschutz", Metadata: &schema})
	if err != nil {
		t.Fatal(err)
	}
	if err = write(1, value); err == nil {
		t.Fatal("obsolete alarm revision accepted")
	}
	if err = write(next.Revision, value); err != nil {
		t.Fatal(err)
	}
	captured, err := store.Template(ctx, token, project, TemplateCommand{Action: "capture", Name: "Frostüberwachung", Device: child.ParentID, Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ed.Save(ctx, token, project, editor.Edit{RowID: child.ID, ExpectedRevision: child.Revision, Field: "alarm", Value: "", OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = change(Change{Action: "catalog.delete", ID: definition.ID, Revision: next.Revision}); !errors.As(err, &used) {
		t.Fatal("immutable template lost its alarm", err)
	}
	reduced := schema
	reduced.Fields = reduced.Fields[1:]
	if _, err = change(Change{Action: "catalog.update", ID: definition.ID, Revision: next.Revision, Name: "Frost", Metadata: &reduced}); !errors.As(err, &used) {
		t.Fatal("immutable template lost its field", err)
	}
	if _, err = change(Change{Action: "catalog.update", ID: unit.ID, Revision: unit.Revision, Name: "Fahrenheit", Metadata: &alarms.Metadata{Symbol: "°F"}}); !errors.As(err, &used) {
		t.Fatal("stored numeric value could change units", err)
	}
	delay := makeEntry("alarm_field", "Verzögerung", &alarms.Metadata{Type: "duration"})
	schema.Fields = append(schema.Fields, alarms.Field{ID: delay.ID, Required: true, Default: "30"})
	updated, err := change(Change{Action: "catalog.update", ID: definition.ID, Revision: next.Revision, Name: "Frostwarnung", Metadata: &schema})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := store.Template(ctx, token, project, TemplateCommand{Action: "apply", Name: "T-FROST", Template: captured.ID, Version: 1, Operation: rand.Text()})
	if err != nil {
		t.Fatal("compatible older template", err)
	}
	copiedRows, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, r := range copiedRows.Rows {
		if r.ParentID != copied.ID || r.Values["alarm"] == "" {
			continue
		}
		var binding alarms.Binding
		if err := json.Unmarshal([]byte(r.Values["alarm"]), &binding); err != nil {
			t.Fatal(err)
		}
		found = binding.Revision == updated.Revision && binding.Values[temperature.ID] == "-1.25" && binding.Values[delay.ID] == "30"
	}
	if !found {
		t.Fatal("copied values or new default lost")
	}
	ref := int64(42)
	positions := alarms.Metadata{Reference: &ref, Values: []alarms.StateValue{{Position: 3, Text: "Bereit"}}}
	makeEntry("state_text", "Betriebswerte", &positions)
	if _, err = change(Change{Action: "catalog.create", Kind: "state_text", Name: "Zweite Liste", Metadata: &positions}); err == nil {
		t.Fatal("duplicate reference accepted")
	}
	positions.Values = append(positions.Values, alarms.StateValue{Position: 3, Text: "Ein"})
	if _, err = change(Change{Action: "catalog.create", Kind: "state_text", Name: "Doppelt", Metadata: &positions}); err == nil {
		t.Fatal("duplicate position accepted")
	}
}
