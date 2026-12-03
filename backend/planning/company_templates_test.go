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

func TestCompanyTemplatesVersionsImportAndApply(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	users := access.Store{Pool: pool}
	login := func() (string, access.Workspace) {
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
		return token, ws
	}
	token, ws := login()
	command := func(c CompanyTemplateCommand) (Result, error) {
		c.Operation = rand.Text()
		return store.CompanyTemplateChange(ctx, token, ws.TenantID, c)
	}
	list, err := store.CompanyTemplates(ctx, token, ws.TenantID)
	if err != nil || len(list.Templates) != 2 || !list.CanManage {
		t.Fatal("demo templates", list, err)
	}
	valve := list.Templates[1]
	if valve.Name != "Ventil stetig" || valve.ActiveVersion != 1 {
		t.Fatal("demo valve", valve)
	}
	part, err := store.CompanyCatalogChange(ctx, token, ws.TenantID, Change{Operation: rand.Text(), Action: "catalog.create", Kind: "system_part", Name: "Förderung"})
	if err != nil {
		t.Fatal(err)
	}
	apparat, err := store.CompanyCatalogChange(ctx, token, ws.TenantID, Change{Operation: rand.Text(), Action: "catalog.create", Kind: "device_type", Name: "Pumpe", Parent: part.ID})
	if err != nil {
		t.Fatal(err)
	}
	valve.ApparatIDs = []string{apparat.ID}

	body := TemplateBody{Device: map[string]string{"name": "Pumpe", "designation": "X"}, Children: []map[string]string{
		{"fixedText": "Betrieb", "softwareType": "BI", "softwareNumber": "1"},
		{"fixedText": "Betrieb", "softwareType": "BI", "softwareNumber": "2"},
	}}
	created, err := command(CompanyTemplateCommand{Action: "template.create", Name: "Pumpe", ApparatIDs: valve.ApparatIDs, Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = command(CompanyTemplateCommand{Action: "template.create", Name: "Ungültig", Body: &TemplateBody{Device: map[string]string{}, Children: []map[string]string{{"softwareType": "XX"}}}}); !errors.As(err, new(editor.Invalid)) {
		t.Fatal("invalid object accepted", err)
	}
	body.Children = append(body.Children, map[string]string{"fixedText": "Störung", "softwareType": "BI", "softwareNumber": "3"})
	saved, err := command(CompanyTemplateCommand{Action: "template.save", ID: created.ID, Revision: created.Revision, Name: "Pumpe", Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = command(CompanyTemplateCommand{Action: "template.save", ID: created.ID, Revision: created.Revision, Name: "Pumpe", Body: &body}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale save accepted", err)
	}

	project := ws.ProjectID
	imported, err := store.Template(ctx, token, project, TemplateCommand{Action: "import", Template: created.ID, Version: 1, Operation: rand.Text()})
	if err != nil || imported.Revision != 1 {
		t.Fatal("import", imported, err)
	}
	upgraded, err := store.Template(ctx, token, project, TemplateCommand{Action: "import", Template: created.ID, Version: 2, Operation: rand.Text()})
	if err != nil || upgraded.ID != imported.ID || upgraded.Revision != 2 {
		t.Fatal("upgrade", upgraded, err)
	}
	device, err := store.Template(ctx, token, project, TemplateCommand{Action: "apply", Template: imported.ID, Version: 2, Name: "P01", Operation: rand.Text()})
	if err != nil {
		t.Fatal("apply", err)
	}
	var children int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM editor_rows WHERE tenant_id=$1 AND parent_id::text=$2", ws.TenantID, device.ID).Scan(&children); err != nil || children != 3 {
		t.Fatal("objects", children, err)
	}
	state, err := store.State(ctx, token, project)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tpl := range state.Templates {
		found = found || (tpl.ID == imported.ID && tpl.Source == created.ID && tpl.SourceVersion == 2)
	}
	if !found {
		t.Fatal("project template source", state.Templates)
	}
	// Activating an older version keeps the project copy and blocks deletion while in use.
	if _, err = command(CompanyTemplateCommand{Action: "template.activate", ID: created.ID, Revision: saved.Revision, Version: 1}); err != nil {
		t.Fatal(err)
	}
	var used InUse
	if _, err = command(CompanyTemplateCommand{Action: "template.delete", ID: created.ID, Revision: saved.Revision + 1}); !errors.As(err, &used) {
		t.Fatal("used template deleted", err)
	}
	// Another company sees no templates, and a capture from its project is refused.
	other, foreign := login()
	if _, err = store.CompanyTemplates(ctx, other, ws.TenantID); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign read", err)
	}
	if _, err = command(CompanyTemplateCommand{Action: "template.capture", Name: "Fremd", Project: foreign.ProjectID, Device: device.ID}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign capture", err)
	}
	captured, err := command(CompanyTemplateCommand{Action: "template.capture", Name: "Aus Projekt", Project: project, Device: device.ID})
	if err != nil {
		t.Fatal("capture", err)
	}
	raw, err := store.CompanyTemplateBody(ctx, token, ws.TenantID, captured.ID, 1)
	if err != nil || len(raw) == 0 {
		t.Fatal("captured body", err)
	}
}
