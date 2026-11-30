package organization

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestTeamParticipationAndRevocation(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	org := Store{pool}
	users := access.Store{Pool: pool}
	issuer := rand.Text()
	login := func(name string, secret string) (string, access.Workspace) {
		t.Helper()
		var invite []byte
		if secret != "" {
			invite = access.Digest(secret)
		}
		token, err := users.StartSession(ctx, access.Identity{Issuer: issuer, Subject: name, Email: name + issuer + "@example.test"}, invite)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := users.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, ws
	}
	admin, ws := login("admin", "")
	other, _ := login("foreign", "")
	tenant, project := ws.TenantID, ws.ProjectID
	if _, err := org.State(ctx, other, tenant, project); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign organization", err)
	}
	newMember := func(name string) (string, string) {
		t.Helper()
		secret, _, err := users.Invite(ctx, admin, project, name+issuer+"@example.test", "reader")
		if err != nil {
			t.Fatal(err)
		}
		token, _ := login(name, secret)
		var id string
		if err = pool.QueryRow(ctx, "SELECT id FROM identities WHERE issuer=$1 AND subject=$2", issuer, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return token, id
	}
	member, mid := newMember("member")
	change := func(c Command) {
		t.Helper()
		if _, err := org.Change(ctx, admin, tenant, project, c); err != nil {
			t.Fatalf("%s: %v", c.Action, err)
		}
	}
	change(Command{Action: "team.create", Name: "HLK"})
	change(Command{Action: "role.create", Name: "Planprüfung", Rights: map[string]string{"planning": "read"}})
	state, err := org.State(ctx, admin, tenant, project)
	if err != nil {
		t.Fatal(err)
	}
	type item struct {
		ID      string
		Version int64
		Members []struct{ PersonID string }
	}
	var teams, roles []item
	if err = json.Unmarshal(state.Teams, &teams); err != nil || len(teams) != 1 {
		t.Fatal("teams", err)
	}
	if err = json.Unmarshal(state.Roles, &roles); err != nil || len(roles) != 1 {
		t.Fatal("roles", err)
	}
	team := teams[0]
	if _, err := org.Change(ctx, admin, tenant, "", Command{Action: "team.remove", ID: team.ID, Version: 1, Person: team.Members[0].PersonID}); !errors.Is(err, errLastOwner) {
		t.Fatal("last owner", err)
	}
	change(Command{Action: "team.member", ID: team.ID, Version: 1, Person: mid, TeamRole: "manager"})
	if _, err := org.Change(ctx, member, tenant, "", Command{Action: "team.member", ID: team.ID, Version: 2, Person: mid, TeamRole: "owner"}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("manager elevation", err)
	}
	if _, err := org.Change(ctx, admin, tenant, "", Command{Action: "team.update", ID: team.ID, Version: 1, Name: "stale"}); !errors.Is(err, errConflict) {
		t.Fatal("optimistic version", err)
	}
	ids := []string{roles[0].ID}
	cmd := Command{Action: "project.preview", Team: team.ID, Roles: &ids, AccessRole: "editor"}
	seats, err := org.Change(ctx, admin, tenant, project, cmd)
	if err != nil || seats.Additional != 1 {
		t.Fatal("seat preview", seats, err)
	}
	cmd.Action = "project.assign"
	change(cmd)
	current, err := users.Workspace(ctx, member)
	if err != nil || len(current.Projects) != 1 || current.Projects[0].CanWrite {
		t.Fatal("phase read", err)
	}
	change(Command{Action: "role.update", ID: roles[0].ID, Version: 1, Name: "Planung", Rights: map[string]string{"planning": "write"}})
	current, err = users.Workspace(ctx, member)
	if err != nil || !current.Projects[0].CanWrite {
		t.Fatal("phase write", err)
	}
	change(Command{Action: "phase.create", Name: "Abnahme"})
	var phase string
	if err := pool.QueryRow(ctx, "SELECT id FROM org_phases WHERE tenant_id=$1 AND name='Abnahme'", tenant).Scan(&phase); err != nil {
		t.Fatal(err)
	}
	if _, err := org.Change(ctx, admin, tenant, project, Command{Action: "phase.update", ID: phase, Version: 1, Name: "Planung"}); !errors.Is(err, access.ErrInput) {
		t.Fatal("ambiguous phase name", err)
	}
	var second string
	if err := pool.QueryRow(ctx, "INSERT INTO projects(tenant_id,id,name) VALUES($1,gen_random_uuid(),'Werkhof') RETURNING id", tenant).Scan(&second); err != nil {
		t.Fatal(err)
	}
	var order string
	if err := pool.QueryRow(ctx, `INSERT INTO billing_orders(request_id,buyer_hash,email,company,plan,monthly_cents,setup_cents,seats,tenant_id,status)
 VALUES(gen_random_uuid(),$1,'fixture@example.test','Prüfung','starter',14900,0,2,$2,'active') RETURNING id`, access.Digest(issuer), tenant).Scan(&order); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO company_subscriptions VALUES($1,$2,'starter',14900,2,'active')", tenant, order); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE project_members SET role=role WHERE tenant_id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO project_members(tenant_id,project_id,person_id,role) SELECT tenant_id,$2,person_id,role FROM project_members WHERE tenant_id=$1 AND role='owner'", tenant, second); err != nil {
		t.Fatal(err)
	}
	cmd.Action = "project.preview"
	seats, err = org.Change(ctx, admin, tenant, second, cmd)
	if err != nil || seats.Additional != 0 || seats.Available == nil || *seats.Available != 0 {
		t.Fatal("occupied second project preview", seats, err)
	}
	cmd.Action = "project.assign"
	if _, err := org.Change(ctx, admin, tenant, second, cmd); err != nil {
		t.Fatal(err)
	}
	var occupied int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM edit_seats WHERE tenant_id=$1", tenant).Scan(&occupied); err != nil || occupied != 2 {
		t.Fatal("same person used a second seat", occupied, err)
	}
	change(Command{Action: "role.archive", ID: roles[0].ID, Version: 2})
	current, err = users.Workspace(ctx, member)
	if err != nil || len(current.Projects) != 0 {
		t.Fatal("archived role grants visibility", err)
	}
}
