package editor

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
)

func TestEditsAndDelivery(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	accounts := access.Store{Pool: pool}
	login := func() string {
		t.Helper()
		id := rand.Text()
		token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	owner, outsider := login(), login()
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	project := ws.ProjectID
	snapshot, err := s.Snapshot(ctx, owner, project)
	if err != nil || snapshot.Cursor != 0 || len(snapshot.Rows) != 4 || !snapshot.CanWrite {
		t.Fatalf("snapshot: %v %+v", err, snapshot)
	}
	if _, err = s.Snapshot(ctx, outsider, project); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign snapshot")
	}
	var device, bacnet Row
	for _, row := range snapshot.Rows {
		if row.Kind == "device" {
			device = row
		} else {
			bacnet = row
		}
	}
	command := Edit{device.ID, "name", "Aussentemperatur", device.Revision, rand.Text()}
	// Race two requests for one revision, then replay the winner after a lost response.
	commands := []Edit{command, command}
	commands[1].OperationID = rand.Text()
	commands[1].Value = "Zuluft"
	var changes [2]Change
	var errs [2]error
	var wg sync.WaitGroup
	for i := range commands {
		wg.Add(1)
		go func() { defer wg.Done(); changes[i], errs[i] = s.Save(ctx, owner, project, commands[i]) }()
	}
	wg.Wait()
	winner := 0
	if errs[0] != nil {
		winner = 1
	}
	var conflict Conflict
	if errs[winner] != nil || changes[winner].Cursor != 1 || !errors.As(errs[1-winner], &conflict) || conflict.Current.Revision != 2 {
		t.Fatalf("concurrent outcomes: %v", errs)
	}
	retry, err := s.Save(ctx, owner, project, commands[winner])
	if err != nil || retry.Cursor != 1 || retry.Row.Revision != 2 {
		t.Fatalf("replay: %v", err)
	}
	reuse := commands[winner]
	reuse.Value = "Andere Anlage"
	if _, err = s.Save(ctx, owner, project, reuse); !errors.Is(err, ErrOperation) {
		t.Fatal("operation reused for different edit")
	}
	var before, after, actor string
	var count int
	err = pool.QueryRow(ctx, "SELECT before_value,after_value,actor_id::text FROM editor_changes WHERE tenant_id=$1 AND project_id=$2", ws.TenantID, project).Scan(&before, &after, &actor)
	if err != nil || before != device.Values["name"] || after != commands[winner].Value || actor == "" {
		t.Fatal("history mismatch", err)
	}
	connection := ""
	defer func() { s.leave(connection) }()
	batch, err := s.poll(ctx, owner, project, snapshot.Cursor, &connection)
	if err != nil || len(batch.Changes) != 1 || len(batch.People) != 1 || batch.Changes[0].Row.ID != device.ID {
		t.Fatalf("catchup: %v %+v", err, batch)
	}
	if batch, err = s.poll(ctx, owner, project, retry.Cursor, &connection); err != nil || len(batch.Changes) != 0 {
		t.Fatalf("resume: %v", err)
	}
	// Presence carries where the person works; only the session's own rows move.
	if err = s.Locate(ctx, owner, project, "device:"+device.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Locate(ctx, owner, project, "elsewhere"); !errors.Is(err, access.ErrInput) {
		t.Fatal("free-form location accepted", err)
	}
	if err = s.Locate(ctx, outsider, project, ""); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign location update", err)
	}
	if batch, err = s.poll(ctx, owner, project, retry.Cursor, &connection); err != nil || len(batch.People) != 1 || batch.People[0].Location != "device:"+device.ID || batch.People[0].Email == "" {
		t.Fatalf("located presence: %v %+v", err, batch.People)
	}
	if batch.People[0].Device == "" {
		t.Fatal("device location without label")
	}
	// A tab heartbeat counts the session without touching its stream location.
	people, _, err := s.Beat(ctx, owner, project, "structure")
	if err != nil || len(people) != 1 {
		t.Fatalf("beat: %v %+v", err, people)
	}
	if _, _, err = s.Beat(ctx, owner, project, "../x"); !errors.Is(err, access.ErrInput) {
		t.Fatal("free-form section accepted")
	}
	if _, _, err = s.Beat(ctx, outsider, project, "structure"); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign heartbeat")
	}
	if batch, err = s.poll(ctx, owner, project, 99, &connection); err != nil || !batch.Reset {
		t.Fatal("future cursor requires fresh snapshot")
	}
	var invalid Invalid
	if _, err = s.Save(ctx, owner, project, Edit{bacnet.ID, "softwareNumber", "-2", bacnet.Revision, rand.Text()}); !errors.As(err, &invalid) || invalid.Field != "softwareNumber" {
		t.Fatalf("invalid BACnet number: %v", err)
	}
	sameText := Edit{bacnet.ID, "fixedText", "Raumtemperatur", bacnet.Revision, rand.Text()}
	if _, err = s.Save(ctx, owner, project, sameText); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields) VALUES($1,$2,'bacnet',$3,$4)", ws.TenantID, project, bacnet.ParentID, bacnet.Values); err == nil {
		t.Fatal("duplicate software address accepted")
	}
	if _, err = pool.Exec(ctx, "INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields) VALUES($1,$2,'bacnet',$3,$4)", ws.TenantID, project, bacnet.ID, bacnet.Values); err == nil {
		t.Fatal("invalid BACnet parent accepted")
	}
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM editor_changes WHERE tenant_id=$1 AND project_id=$2", ws.TenantID, project).Scan(&count); err != nil || count != 2 {
		t.Fatal("journal count", count, err)
	}
	if batch, err = s.poll(ctx, outsider, project, 0, &connection); !errors.Is(err, access.ErrDenied) || len(batch.Changes) != 0 || len(batch.People) != 0 {
		t.Fatal("foreign stream metadata")
	}
	if _, err = pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", access.Digest(owner)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.poll(ctx, owner, project, 0, &connection); !errors.Is(err, access.ErrSession) {
		t.Fatal("revoked stream session")
	}
}

func TestCustomerFirstLogin(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	id := rand.Text()
	start := access.CustomerStart{Reference: id, Email: id + "@example.test", Company: "Alpenplanung", Project: "Spital West"}
	var first access.Destination
	for i := 0; i < 2; i++ {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			dest, err := access.ProvisionCustomer(ctx, tx, start)
			if i == 0 {
				first = dest
			} else if first != dest {
				t.Fatal("duplicate provisioning")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		session, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: start.Email}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := accounts.Workspace(ctx, session)
		if err != nil || len(ws.Tenants) != 1 || len(ws.Projects) != 1 || ws.TenantID != first.Tenant || ws.Projects[0].ID != first.Project {
			t.Fatalf("first customer project: %v %+v", err, ws)
		}
		snapshot, err := (Store{pool}).Snapshot(ctx, session, first.Project)
		if err != nil || !snapshot.CanWrite || len(snapshot.Rows) != 0 {
			t.Fatal("customer editor not ready", err)
		}
	}
}
