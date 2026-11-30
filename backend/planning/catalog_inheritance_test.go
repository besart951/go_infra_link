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
	"github.com/jackc/pgx/v5"
)

func TestTypeSchemaInheritanceAndAlarmOrigins(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	users := access.Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	uid := rand.Text()
	token, err := users.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: uid, Email: uid + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	project := ws.ProjectID
	change := func(c Change) (Result, error) { c.Operation = rand.Text(); return store.Change(ctx, token, project, c) }
	create := func(kind, name string, m alarms.Metadata) Result {
		t.Helper()
		r, e := change(Change{Action: "catalog.create", Kind: kind, Name: name, Metadata: &m})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	unit := create("unit", "Kelvin", alarms.Metadata{Symbol: "K"})
	threshold := create("alarm_field", "Schwelle", alarms.Metadata{Type: "number", DefaultUnit: unit.ID})
	status := create("alarm_field", "Status", alarms.Metadata{Type: "enum"})
	locked := false
	mapped := alarms.Metadata{Fields: []alarms.Field{
		{ID: threshold.ID, Key: "limit", Group: "Auslösung", Default: "5", Unit: unit.ID, Validation: json.RawMessage(`{"min":0,"max":20,"step":0.5}`)},
		{ID: status.ID, Key: "status", Default: "Ein", Editable: &locked, Validation: json.RawMessage(`{"options":["Ein","Aus"]}`)},
	}}
	typ := create("alarm_type", "Grenzwert", mapped)
	defDefault := "8"
	schema := alarms.Metadata{Inherit: true, TypeRevision: 1, AlarmType: typ.ID, Overrides: []alarms.Override{{ID: threshold.ID, Default: &defDefault}}}
	def := create("alarm_definition", "Grenzwert Keller", schema)
	data, err := store.State(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range data.Catalog {
		if entry.ID == def.ID && (entry.Metadata.Fields[0].Default != "8" || entry.Metadata.Fields[0].MappingID == "" || entry.Metadata.Fields[0].Unit != unit.ID) {
			t.Fatal("incomplete effective definition")
		}
	}
	snap, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	var row editor.Row
	for _, v := range snap.Rows {
		if v.Kind == "bacnet" {
			row = v
			break
		}
	}
	write := func(b alarms.Binding, fromFile bool) (alarms.Binding, error) {
		t.Helper()
		raw, _ := json.Marshal(b)
		e := editor.Edit{RowID: row.ID, ExpectedRevision: row.Revision, OperationID: rand.Text(), Field: "alarm", Value: string(raw)}
		var c editor.Change
		var err error
		if fromFile {
			err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				c, err = editor.ImportTxHash(ctx, tx, access.Digest(token), project, e)
				return err
			})
		} else {
			c, err = ed.Save(ctx, token, project, e)
		}
		var stored alarms.Binding
		if err == nil {
			row = c.Row
			if json.Unmarshal([]byte(row.Values["alarm"]), &stored) != nil {
				t.Fatal("bad stored binding")
			}
		}
		return stored, err
	}
	b := alarms.Binding{DefinitionID: def.ID, Revision: 1, Values: map[string]string{}, Sources: map[string]string{threshold.ID: "import"}}
	b, err = write(b, false)
	if err != nil || b.Sources[threshold.ID] != "default" || b.Values[threshold.ID] != "8" {
		t.Fatal("materialised defaults", err, b)
	}
	b.Values[threshold.ID] = "8.1"
	if _, err = write(b, false); err == nil {
		t.Fatal("step rejected only by UI")
	}
	b.Values[threshold.ID] = "8.5"
	b.Sources[threshold.ID] = "import"
	b, err = write(b, false)
	if err != nil || b.Sources[threshold.ID] != "user" {
		t.Fatal("untrusted origin", err, b)
	}
	b.Values[status.ID] = "Aus"
	if _, err = write(b, false); err == nil {
		t.Fatal("locked field writable")
	}
	b.Values[status.ID] = "Ein"
	b.Values[threshold.ID] = "10"
	b, err = write(b, true)
	if err != nil || b.Sources[threshold.ID] != "import" || b.Sources[status.ID] != "default" {
		t.Fatal("import origin", err, b)
	}
	// A copy is trusted to retain source provenance; repeat requests with the same raw editor command stay idempotent.
	capture, e := store.Template(ctx, token, project, TemplateCommand{Action: "capture", Name: "Grenzprüfung", Device: row.ParentID, Operation: rand.Text()})
	if e != nil {
		t.Fatal(e)
	}
	clone, e := store.Template(ctx, token, project, TemplateCommand{Action: "apply", Name: "GRENZ-NEU", Template: capture.ID, Version: 1, Operation: rand.Text()})
	if e != nil {
		t.Fatal(e)
	}
	snapshot, err := ed.Snapshot(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	foundCopied := false
	for _, child := range snapshot.Rows {
		if child.ParentID == clone.ID && child.Values["alarm"] != "" {
			var cloned alarms.Binding
			err = json.Unmarshal([]byte(child.Values["alarm"]), &cloned)
			if err != nil {
				t.Fatal(err)
			}
			foundCopied = cloned.Sources[threshold.ID] == "import"
		}
	}
	if !foundCopied {
		t.Fatal("copied source lost")
	}
	// Local wizard drafts copy only the origin of values verified against this project template.
	var position int
	err = pool.QueryRow(ctx, `SELECT item.n-1 FROM template_versions,
   jsonb_array_elements_text(body->'childIds') WITH ORDINALITY AS item(id,n)
   WHERE project_id=$1 AND template_id=$2 AND version=1 AND item.id=$3`, project, capture.ID, row.ID).Scan(&position)
	if err != nil {
		t.Fatal(err)
	}
	wizardDraft := editor.NewDraft{DraftID: "draft-50100000-0000-4000-8000-000000000001", Kind: "bacnet", ParentID: row.ParentID,
		Template: &editor.DraftTemplate{ID: capture.ID, Version: 1, Index: position},
		Values:   map[string]string{"fixedText": "Prüfung Vorlage", "softwareType": "AI", "softwareNumber": "160", "alarm": row.Values["alarm"]}}
	checkWizard := func(operation, source string) {
		t.Helper()
		result, err := ed.SaveBatch(ctx, token, project, editor.Batch{OperationID: operation, Creates: []editor.NewDraft{wizardDraft}})
		if err != nil || len(result.Changes) != 1 {
			t.Fatalf("wizard: %v", err)
		}
		var stored alarms.Binding
		if err = json.Unmarshal([]byte(result.Changes[0].Row.Values["alarm"]), &stored); err != nil || stored.Sources[threshold.ID] != source {
			t.Fatalf("wizard source: %v, %v", stored.Sources, err)
		}
	}
	checkWizard("50100000-0000-4000-8000-000000000002", "import")
	var changed alarms.Binding
	if err = json.Unmarshal([]byte(row.Values["alarm"]), &changed); err != nil {
		t.Fatal(err)
	}
	changed.Values[threshold.ID] = "10.5"
	changedJSON, _ := json.Marshal(changed)
	wizardDraft.Values["alarm"] = string(changedJSON)
	wizardDraft.Values["softwareNumber"] = "161"
	checkWizard("50100000-0000-4000-8000-000000000003", "user")
	wizardDraft.Template.Version = 2
	wizardDraft.Values["softwareNumber"] = "162"
	if _, err = ed.SaveBatch(ctx, token, project, editor.Batch{OperationID: "50100000-0000-4000-8000-000000000004", Creates: []editor.NewDraft{wizardDraft}}); err == nil {
		t.Fatal("unknown source accepted")
	}

	userAlarm := alarms.Binding{DefinitionID: def.ID, Revision: 1, Values: map[string]string{threshold.ID: "13.5", status.ID: "Ein"}, Sources: map[string]string{threshold.ID: "import"}}
	raw, _ := json.Marshal(userAlarm)
	input := editor.NewRow{ParentID: row.ParentID, Kind: "bacnet", OperationID: rand.Text(), Values: map[string]string{"fixedText": "Testmelder", "softwareType": "AI", "softwareNumber": "159", "alarm": string(raw)}}
	first, e := ed.Create(ctx, token, project, input)
	if e != nil {
		t.Fatal(e)
	}
	var storedNew alarms.Binding
	if json.Unmarshal([]byte(first.Row.Values["alarm"]), &storedNew) != nil || storedNew.Sources[threshold.ID] != "user" {
		t.Fatal("create trusted fake origin")
	}
	replay, e := ed.Create(ctx, token, project, input)
	if e != nil || replay.Cursor != first.Cursor {
		t.Fatal("alarm create replay", e)
	}
	input.Values["alarm"] = ""
	if _, e = ed.Create(ctx, token, project, input); !errors.Is(e, editor.ErrOperation) {
		t.Fatal("reused create accepted", e)
	}
	b.Reset = []string{threshold.ID}
	b, err = write(b, false)
	if err != nil || b.Sources[threshold.ID] != "default" || b.Values[threshold.ID] != "8" {
		t.Fatal("reset", err, b)
	}
	mapped.Fields[0].Validation = json.RawMessage(`{"max":16}`)
	r, err := change(Change{Action: "catalog.update", ID: typ.ID, Revision: 1, Name: "Grenzwert", Metadata: &mapped})
	if err != nil || r.Revision != 2 {
		t.Fatal("type update", err)
	}
	if _, err = write(b, false); err == nil {
		t.Fatal("stale effective revision accepted")
	}
	schema.TypeRevision = 1
	if _, err = change(Change{Action: "catalog.create", Kind: "alarm_definition", Name: "Veraltet", Metadata: &schema}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale type form", err)
	}
	b.Revision = 2
	b, err = write(b, false)
	if err != nil || b.Sources[threshold.ID] != "default" {
		t.Fatal("compatible update", err, b)
	}
	mapped.Fields = mapped.Fields[1:]
	if _, err = change(Change{Action: "catalog.update", ID: typ.ID, Revision: 2, Name: "Grenzwert", Metadata: &mapped}); err == nil {
		t.Fatal("orphan override accepted")
	}
}
