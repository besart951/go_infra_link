package planning

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
)

func TestAlarmSchemaChangesProtectObjectsAndOldTemplates(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	users := access.Store{Pool: pool}
	id := rand.Text()
	token, err := users.StartSession(ctx, access.Identity{Issuer: "test", Subject: id, Email: id + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	store := Store{pool}
	ed := editor.Store{Pool: pool}
	project := ws.ProjectID
	change := func(c Change) (Result, error) { c.Operation = rand.Text(); return store.Change(ctx, token, project, c) }
	create := func(kind, name string, m alarms.Metadata) string {
		t.Helper()
		r, err := change(Change{Action: "catalog.create", Kind: kind, Name: name, Metadata: &m})
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	number := create("alarm_field", "Grenze", alarms.Metadata{Type: "number"})
	label := create("alarm_field", "Hinweis", alarms.Metadata{Type: "string"})
	mode := create("alarm_field", "Stufe", alarms.Metadata{Type: "enum"})
	extra := create("alarm_field", "Zusatz", alarms.Metadata{Type: "string"})
	schema := alarms.Metadata{Fields: []alarms.Field{
		{ID: number, Key: "limit", Default: "5", Validation: json.RawMessage(`{"max":20}`)},
		{ID: label, Key: "label"},
		{ID: mode, Key: "level", Default: "ok", Validation: json.RawMessage(`{"options":["ok","warn"]}`)},
		{ID: extra, Key: "extra"},
	}}
	typ := create("alarm_type", "Eingang", schema)
	snap, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	var row editor.Row
	for _, r := range snap.Rows {
		if r.Kind == "bacnet" {
			row = r
			break
		}
	}
	save := func(binding alarms.Binding, fromFile bool) (alarms.Binding, error) {
		t.Helper()
		raw, err := json.Marshal(binding)
		if err != nil {
			t.Fatal(err)
		}
		input := editor.Edit{RowID: row.ID, Field: "alarm", ExpectedRevision: row.Revision, Value: string(raw), OperationID: rand.Text()}
		var result editor.Change
		if fromFile {
			err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				var e error
				result, e = editor.ImportTxHash(ctx, tx, access.Digest(token), project, input)
				return e
			})
		} else {
			result, err = ed.Save(ctx, token, project, input)
		}
		if err != nil {
			return alarms.Binding{}, err
		}
		row = result.Row
		var stored alarms.Binding
		if err = json.Unmarshal([]byte(row.Values["alarm"]), &stored); err != nil {
			t.Fatal(err)
		}
		return stored, nil
	}
	b, err := save(alarms.Binding{AlarmTypeID: typ, Revision: 1, Values: map[string]string{number: "15", label: "Raum", mode: "warn"}}, true)
	if err != nil || b.DefinitionID != "" || b.AlarmTypeID != typ || b.Sources[number] != "import" || !strings.Contains(row.Values["alarm"], `"definitionId":null`) {
		t.Fatalf("type-only alarm: %v, %v", err, b)
	}
	mustBeInUse := func(c Change) {
		t.Helper()
		_, err := change(c)
		var used InUse
		if !errors.As(err, &used) {
			t.Fatalf("expected in-use for %s: %v", c.Action, err)
		}
	}
	mustBeInUse(Change{Action: "catalog.delete", ID: typ, Revision: 1})
	constraint := func(n int, alter func(*alarms.Field)) Change {
		m := schema
		m.Fields = slices.Clone(schema.Fields)
		alter(&m.Fields[n])
		return Change{Action: "catalog.update", ID: typ, Revision: 1, Name: "Eingang", Metadata: &m}
	}
	rangeLimit := constraint(0, func(f *alarms.Field) { f.Validation = json.RawMessage(`{"max":10}`) })
	mustBeInUse(rangeLimit)
	mustBeInUse(constraint(1, func(f *alarms.Field) { f.Validation = json.RawMessage(`{"regex":"^Z"}`) }))
	mustBeInUse(constraint(2, func(f *alarms.Field) { f.Validation = json.RawMessage(`{"options":["ok"]}`) }))
	mustBeInUse(constraint(3, func(f *alarms.Field) { f.Required = true }))
	mustBeInUse(constraint(0, func(f *alarms.Field) { v := false; f.Editable = &v }))

	cap, err := store.Template(ctx, token, project, TemplateCommand{Action: "capture", Name: "Typalarm", Device: row.ParentID, Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	// The latest device and latest template version now satisfy max=10. Only version 1 still holds 15.
	b.Values[number] = "7"
	b, err = save(b, false)
	if err != nil || b.Sources[number] != "user" {
		t.Fatal(err, b)
	}
	_, err = store.Template(ctx, token, project, TemplateCommand{Action: "capture", Name: "Typalarm", Template: cap.ID, Version: 1, Device: row.ParentID, Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	mustBeInUse(rangeLimit)

	// A directly edited named definition is checked independently of its type.
	defSchema := alarms.Metadata{Inherit: true, TypeRevision: 1, AlarmType: typ}
	def := create("alarm_definition", "Meldung Technik", defSchema)
	b.DefinitionID = def
	b.Values[number] = "15"
	b, err = save(b, false)
	if err != nil || b.Sources[number] != "user" {
		t.Fatal(err, b)
	}
	defSchema.Overrides = []alarms.Override{{ID: number, Validation: json.RawMessage(`{"max":10}`)}}
	mustBeInUse(Change{Action: "catalog.update", ID: def, Revision: 1, Name: "Meldung Technik", Metadata: &defSchema})
	wrong := b
	wrong.AlarmTypeID = def
	if _, err = save(wrong, false); err == nil {
		t.Fatal("accepted unrelated type and definition")
	}
	if _, err = change(constraint(0, func(f *alarms.Field) { f.Validation = json.RawMessage(`{"max":18}`) })); err != nil {
		t.Fatal("compatible bound", err)
	}
	cloned, err := store.Template(ctx, token, project, TemplateCommand{Action: "apply", Name: "TYPE-OLD", Template: cap.ID, Version: 1, Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range snapshot.Rows {
		if child.ParentID != cloned.ID || child.Values["alarm"] == "" {
			continue
		}
		var clonedBinding alarms.Binding
		if err = json.Unmarshal([]byte(child.Values["alarm"]), &clonedBinding); err != nil || clonedBinding.AlarmTypeID != typ || clonedBinding.DefinitionID != "" || clonedBinding.Revision != 2 || clonedBinding.Values[number] != "15" || clonedBinding.Sources[number] != "import" {
			t.Fatalf("restore type-only source from old template: %+v, %v", clonedBinding, err)
		}
		return
	}
	t.Fatal("cloned object missing")
}
