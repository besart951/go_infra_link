package planning

import (
	"crypto/rand"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestCopiedTemplateResolvesCyclicSiblingReferences(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	store := Store{pool}
	subject := rand.Text()
	token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: subject, Email: subject + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	create := func(kind, parent string, values map[string]string) editor.Row {
		t.Helper()
		saved, err := ed.Create(ctx, token, ws.ProjectID, editor.NewRow{Kind: kind, ParentID: parent, Values: values, OperationID: rand.Text()})
		if err != nil {
			t.Fatal(err)
		}
		return saved.Row
	}
	src := create("device", "", map[string]string{"name": "Fühler", "designation": "Q-REF"})
	a := create("bacnet", src.ID, map[string]string{"fixedText": "Messung", "softwareType": "AI", "softwareNumber": "4"})
	b := create("bacnet", src.ID, map[string]string{"fixedText": "Weitergabe", "softwareType": "AV", "softwareNumber": "5", "softwareReferenceId": a.ID})
	_, err = ed.Save(ctx, token, ws.ProjectID, editor.Edit{RowID: a.ID, Field: "softwareReferenceId", Value: b.ID, ExpectedRevision: a.Revision, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	template, err := store.Template(ctx, token, ws.ProjectID, TemplateCommand{Action: "capture", Device: src.ID, Name: "Fühler mit Referenz", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	copy, err := store.Template(ctx, token, ws.ProjectID, TemplateCommand{Action: "apply", Template: template.ID, Version: 1, Name: "Kopie", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM editor_rows a JOIN editor_rows b ON b.id::text=a.fields->>'softwareReferenceId' AND b.fields->>'softwareReferenceId'=a.id::text
	WHERE a.parent_id=$1 AND b.parent_id=$1 AND a.id<>b.id`, copy.ID).Scan(&count)
	if err != nil || count != 2 {
		t.Fatalf("copy has %d internally referenced objects, %v", count, err)
	}
}
