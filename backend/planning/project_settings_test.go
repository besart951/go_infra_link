package planning

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestProjectCreateRenameDelete(t *testing.T) {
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
	library, err := store.CompanyTemplates(ctx, token, ws.TenantID)
	if err != nil || len(library.Templates) == 0 {
		t.Fatal(library, err)
	}
	create := Change{Operation: rand.Text(), Action: "project.create", Name: "Neubau Nord", Templates: []string{library.Templates[0].ID}}
	created, err := store.Change(ctx, token, ws.ProjectID, create)
	if err != nil {
		t.Fatal(err)
	}
	if retry, err := store.Change(ctx, token, ws.ProjectID, create); err != nil || retry != created {
		t.Fatal("project create not idempotent", retry, err)
	}
	state, err := store.State(ctx, token, created.ID)
	if err != nil || len(state.Templates) != 1 || state.Templates[0].Source != library.Templates[0].ID || !state.Project.CanManage {
		t.Fatal("initial templates", state.Templates, state.Project, err)
	}
	change := func(c Change) (Result, error) {
		c.Operation = rand.Text()
		return store.Change(ctx, token, created.ID, c)
	}
	renamed, err := change(Change{Action: "project.rename", Name: "Neubau Nordflügel", Revision: state.Project.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = change(Change{Action: "project.rename", Name: "Alt", Revision: state.Project.Revision}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale rename accepted", err)
	}
	other, _ := login()
	if _, err = store.Change(ctx, other, created.ID, Change{Operation: rand.Text(), Action: "project.delete", Revision: renamed.Revision}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign delete", err)
	}
	if _, err = change(Change{Action: "project.delete", Revision: renamed.Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.State(ctx, token, created.ID); !errors.Is(err, access.ErrDenied) {
		t.Fatal("deleted project readable", err)
	}
	after, err := users.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range after.Projects {
		if p.ID == created.ID {
			t.Fatal("deleted project listed")
		}
	}
}
