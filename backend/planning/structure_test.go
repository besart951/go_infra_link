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

func TestTypedStructureAndFirstLoginDemo(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	store := Store{pool}
	login := func() (string, string) {
		t.Helper()
		subject := rand.Text()
		token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: subject, Email: subject + "@example.test"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := accounts.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, ws.ProjectID
	}
	owner, project := login()
	_, other := login()
	change := func(c Change) (Result, error) {
		c.Operation = rand.Text()
		return store.Change(ctx, owner, project, c)
	}
	mustChange := func(c Change) Result {
		t.Helper()
		r, err := change(c)
		if err != nil {
			t.Fatalf("%s %s: %v", c.Action, c.Kind, err)
		}
		return r
	}
	invalid := func(c Change, field string) {
		t.Helper()
		_, err := change(c)
		var issue editor.Invalid
		if !errors.As(err, &issue) || issue.Field != field {
			t.Fatalf("%s: got %v", field, err)
		}
	}
	initial, err := store.State(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.Nodes) != 4 || len(initial.Catalog) != 1 || len(initial.Assignments) != 1 {
		t.Fatalf("demo planning: %+v", initial)
	}
	demoNodes := map[string]Node{}
	for _, node := range initial.Nodes {
		demoNodes[node.Kind] = node
	}
	if demoNodes["system"].Parent != demoNodes["controller"].ID ||
		demoNodes["controller"].Parent != demoNodes["cabinet"].ID ||
		demoNodes["cabinet"].Parent != demoNodes["building"].ID ||
		demoNodes["system"].SystemType != initial.Catalog[0].ID ||
		initial.Assignments[0].System != demoNodes["system"].ID {
		t.Fatalf("demo chain: %+v", initial)
	}
	if _, err = store.State(ctx, owner, other); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("foreign demo: %v", err)
	}

	invalid(Change{Action: "node.create", Kind: "building", Name: "Ohne Kennung"}, "code")
	building := mustChange(Change{Action: "node.create", Kind: "building", Name: "Werkhof", Details: &StructureDetails{Code: "werk", BuildingGroup: 2}})
	cabinet := mustChange(Change{Action: "node.create", Kind: "cabinet", Name: "Werkhof Süd", Parent: building.ID, Details: &StructureDetails{}})
	nextCabinet := mustChange(Change{Action: "node.create", Kind: "cabinet", Name: "Werkhof West", Parent: building.ID, Details: &StructureDetails{}})
	invalid(Change{Action: "node.create", Kind: "cabinet", Name: "Doppelt", Parent: building.ID, Details: &StructureDetails{Number: "1"}}, "number")
	controller := mustChange(Change{Action: "node.create", Kind: "controller", Name: "Werkhof SPS", Parent: cabinet.ID, Address: "192.0.2.10", Details: &StructureDetails{Description: "Motor", Subnet: "255.255.255.0", Gateway: "192.0.2.1", VLAN: "42"}})
	nextController := mustChange(Change{Action: "node.create", Kind: "controller", Name: "Werkhof SPS Reserve", Parent: cabinet.ID, Details: &StructureDetails{}})
	invalid(Change{Action: "node.create", Kind: "controller", Name: "Fehler", Parent: cabinet.ID, Details: &StructureDetails{Subnet: "255.1.255.0"}}, "subnet")

	typ := mustChange(Change{Action: "catalog.create", Kind: "system_type", Name: "Lüftung", Code: "luf", NumberMin: 8, NumberMax: 9})
	system := Change{Action: "node.create", Kind: "system", Name: "Zuluft", Parent: controller.ID}
	invalid(system, "systemTypeId")
	system.SystemType = typ.ID
	system.Details = &StructureDetails{Number: "7"}
	invalid(system, "number")
	system.Details = &StructureDetails{DocumentName: "Zuluftschema"}
	first := mustChange(system)
	system.Name = "Abluft"
	second := mustChange(system)
	invalid(system, "number")
	invalid(Change{Action: "catalog.update", ID: typ.ID, Revision: typ.Revision, Name: "Lüftung", Code: "LUF", NumberMin: 9, NumberMax: 9}, "numberMax")
	if _, err := change(Change{Action: "catalog.delete", ID: typ.ID, Revision: typ.Revision}); err == nil {
		t.Fatal("deleted referenced system type")
	} else {
		var used InUse
		if !errors.As(err, &used) || used.Count != 2 {
			t.Fatal(err)
		}
	}

	state, err := store.State(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]Node{}
	for _, node := range state.Nodes {
		nodes[node.ID] = node
	}
	if nodes[building.ID].Details.Code != "WERK" ||
		nodes[cabinet.ID].Details.Number != "1" || nodes[nextCabinet.ID].Details.Number != "2" ||
		nodes[controller.ID].Details.GADevice != "AAA" || nodes[nextController.ID].Details.GADevice != "BAA" ||
		nodes[first.ID].Details.Number != "8" || nodes[second.ID].Details.Number != "9" ||
		nodes[first.ID].Details.DocumentName != "Zuluftschema" {
		t.Fatalf("typed numbering: %+v", state)
	}
}
