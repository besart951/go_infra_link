package jobs

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/xuri/excelize/v2"
)

func TestWorkbookCopyRecoveryAndRevocation(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	accounts := access.Store{Pool: pool}
	plan := planning.Store{Pool: pool}
	ed := editor.Store{Pool: pool}
	id := rand.Text()
	owner, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := ws.ProjectID
	mutate := func(project string, c planning.Change) planning.Result {
		t.Helper()
		c.Operation = rand.Text()
		result, err := plan.Change(ctx, owner, project, c)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	dest := mutate(p, planning.Change{Action: "project.create", Name: "Ziel"}).ID
	createNode := func(project, kind, parent, name string) string {
		c := planning.Change{Action: "node.create", Kind: kind, Parent: parent, Name: name}
		if kind == "building" {
			code := "WERK"
			if project == dest {
				code = "WEST"
			}
			c.Details = &planning.StructureDetails{Code: code, BuildingGroup: 1}
		}
		return mutate(project, c).ID
	}
	building := createNode(p, "building", "", "Werkhof")
	cabinet := createNode(p, "cabinet", building, "A1")
	controller := createNode(p, "controller", cabinet, "PLC 01")
	systemType := mutate(p, planning.Change{Action: "catalog.create", Kind: "system_type", Name: "Heizungstyp", Code: "HEI", NumberMin: 1, NumberMax: 5}).ID
	system := mutate(p, planning.Change{Action: "node.create", Kind: "system", Parent: controller, Name: "Heizung", Details: &planning.StructureDetails{}, SystemType: systemType}).ID
	destBuilding := createNode(dest, "building", "", "West")
	snap, err := ed.Snapshot(ctx, owner, p)
	if err != nil {
		t.Fatal(err)
	}
	var device string
	for _, row := range snap.Rows {
		if row.Kind == "bacnet" {
			device = row.ParentID
		}
	}
	mutate(p, planning.Change{Action: "device.assign", ID: device, Parent: system, Revision: 1})
	admit := func(r Request) string {
		t.Helper()
		jid, err := s.Admit(ctx, owner, p, r)
		if err != nil {
			t.Fatal(err)
		}
		return jid
	}
	process := func(job string) Entry {
		t.Helper()
		for range 15 {
			state, err := s.State(ctx, owner, p)
			if err != nil {
				t.Fatal(err)
			}
			for _, j := range state.Jobs {
				if j.ID == job && (j.Status == "completed" || j.Status == "failed" || j.Status == "revoked") {
					return j
				}
			}
			if _, err = s.Next(ctx); err != nil {
				t.Fatal(err)
			}
		}
		t.Fatal("job did not finish")
		return Entry{}
	}
	export := admit(Request{Kind: "export", Operation: rand.Text()})
	if j := process(export); j.Status != "completed" {
		t.Fatal(j)
	}
	var notified int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE tenant_id=$1 AND project_id=$2 AND kind='job.completed' AND subject='export'", ws.TenantID, p).Scan(&notified); err != nil || notified != 1 {
		t.Fatal("job notification", notified, err)
	}
	_, data, err := s.Download(ctx, owner, p, export)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	values, err := book.GetRows("Geräte")
	if err != nil || len(values) != 5 {
		t.Fatal("workbook rows", err)
	}
	if values[1][1] != "device" {
		t.Fatal("first exported record is not a field device")
	}
	var supplierColumn string
	for i, header := range values[0] {
		if header == "Lieferant" {
			supplierColumn, _ = excelize.CoordinatesToCellName(i+1, 2)
		}
	}
	if supplierColumn == "" {
		t.Fatal("missing imported engineering field")
	}
	if err = book.SetCellStr("Geräte", supplierColumn, "Beispiel AG"); err != nil {
		t.Fatal(err)
	}
	if err = book.SetCellStr("Geräte", "F2", "Druck"); err != nil {
		t.Fatal(err)
	}
	// A row without ID creates a device.
	newLine := len(values) + 1
	for col, value := range map[string]string{"B": "device", "E": "V09", "F": "Neu aus Excel"} {
		if err = book.SetCellStr("Geräte", fmt.Sprintf("%s%d", col, newLine), value); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	// The preview lists exactly the two changed cells and writes nothing.
	before, err := ed.Snapshot(ctx, owner, p)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewImport(ctx, owner, p, buf.Bytes())
	if err != nil || preview.Error != nil || preview.Total != 3 || len(preview.Changes) != 3 || preview.Changes[2].Field != "Neue Zeile" {
		if preview.Error != nil {
			t.Fatalf("preview error row %d field %q", preview.Error.Row, preview.Error.Field)
		}
		t.Fatalf("preview %+v %v", preview, err)
	}
	if preview.Changes[0].Field != "Name" || preview.Changes[0].After != "Druck" || preview.Changes[0].Row != 2 {
		t.Fatalf("preview change %+v", preview.Changes[0])
	}
	unchanged, err := ed.Snapshot(ctx, owner, p)
	if err != nil || unchanged.Cursor != before.Cursor {
		t.Fatal("preview wrote changes", err)
	}
	// An export limited to another building contains no devices.
	if _, err = s.Admit(ctx, owner, p, Request{Kind: "export", Operation: rand.Text(), Nodes: []string{system}}); err == nil {
		t.Fatal("system accepted as export area")
	}
	other := mutate(p, planning.Change{Action: "node.create", Kind: "building", Name: "Lager", Details: &planning.StructureDetails{Code: "LAGR", BuildingGroup: 1}}).ID
	scoped := admit(Request{Kind: "export", Operation: rand.Text(), Nodes: []string{other}})
	if j := process(scoped); j.Status != "completed" {
		t.Fatal(j)
	}
	_, partial, err := s.Download(ctx, owner, p, scoped)
	if err != nil {
		t.Fatal(err)
	}
	partBook, err := excelize.OpenReader(bytes.NewReader(partial))
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := partBook.GetRows("Geräte"); len(rows) != 1 {
		t.Fatal("scoped export rows", len(rows))
	}
	cabinetOnly := admit(Request{Kind: "export", Operation: rand.Text(), Nodes: []string{cabinet}})
	if j := process(cabinetOnly); j.Status != "completed" {
		t.Fatal(j)
	}
	_, partial, _ = s.Download(ctx, owner, p, cabinetOnly)
	partBook, _ = excelize.OpenReader(bytes.NewReader(partial))
	if rows, _ := partBook.GetRows("Geräte"); len(rows) < 2 {
		t.Fatal("cabinet export lost its devices", len(rows))
	}

	imported := admit(Request{Kind: "import", Operation: rand.Text(), File: buf.Bytes()})
	if j := process(imported); j.Status != "completed" {
		t.Fatal(j)
	}
	updated, err := ed.Snapshot(ctx, owner, p)
	if err != nil {
		t.Fatal(err)
	}
	found, created := false, false
	for _, r := range updated.Rows {
		if r.ID == values[1][0] && r.Values["name"] == "Druck" && r.Values["supplier"] == "Beispiel AG" {
			found = true
		}
		if r.Kind == "device" && r.Values["name"] == "Neu aus Excel" {
			created = true
		}
	}
	if !found || !created {
		t.Fatal("import value lost", found, created)
	}
	stale := admit(Request{Kind: "import", Operation: rand.Text(), File: buf.Bytes()})
	if j := process(stale); j.Status != "failed" || j.Detail.Row != 2 || j.Detail.Field != "Revision" {
		t.Fatalf("row error %+v", j)
	}
	copyReq := Request{Kind: "copy", Target: dest, Parent: destBuilding, Node: cabinet, Operation: rand.Text()}
	copied := admit(copyReq)
	claim1, err := s.claim(ctx)
	if err != nil || claim1.ID != copied {
		t.Fatal("first lease", err)
	}
	if _, err = pool.Exec(ctx, "UPDATE project_jobs SET lease_until=now()-interval '1 second' WHERE id=$1", copied); err != nil {
		t.Fatal(err)
	}
	restarted := Store{pool}
	claim2, err := restarted.claim(ctx)
	if err != nil || claim2.ID != copied || claim2.Lease == claim1.Lease {
		t.Fatal("reclaimed lease", err)
	}
	if err = s.finish(ctx, claim1); err != nil {
		t.Fatal(err)
	}
	if err = restarted.finish(ctx, claim2); err != nil {
		t.Fatal(err)
	}
	if duplicate := admit(copyReq); duplicate != copied {
		t.Fatal("duplicate copy")
	}
	target, err := ed.Snapshot(ctx, owner, dest)
	if err != nil || len(target.Rows) != 3 {
		t.Fatalf("copied rows %d %v", len(target.Rows), err)
	}
	tree, err := plan.State(ctx, owner, dest)
	if err != nil || len(tree.Nodes) != 4 || len(tree.Assignments) != 1 || tree.Assignments[0].Device == device {
		t.Fatal("copied links", err)
	}
	report := admit(Request{Kind: "handoff", Operation: rand.Text()})
	process(report)
	_, reportBytes, err := s.Download(ctx, owner, p, report)
	if err != nil || !strings.Contains(string(reportBytes), "PLC 01\tIP-Adresse") {
		t.Fatal("handoff", err)
	}
	abandoned := admit(Request{Kind: "export", Operation: rand.Text()})
	if _, err = pool.Exec(ctx, "UPDATE project_jobs SET status='running',attempts=3,lease=gen_random_uuid(),lease_until=now()-interval '1 second' WHERE id=$1", abandoned); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Next(ctx); err != nil {
		t.Fatal(err)
	}
	if j := process(abandoned); j.Status != "failed" {
		t.Fatal("exhausted claim")
	}
	guestID := rand.Text()
	email := guestID + "@example.test"
	invite, _, err := accounts.Invite(ctx, owner, p, email, "reader")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: guestID, Email: email}, access.Digest(invite))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Download(ctx, guest, p, report); !errors.Is(err, access.ErrDenied) {
		t.Fatal("foreign artifact")
	}
	if state, err := s.State(ctx, guest, p); err != nil || len(state.Notifications) != 0 {
		t.Fatal("foreign recipient", err)
	}
	pending, err := s.Admit(ctx, guest, p, Request{Kind: "export", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := s.claim(ctx)
	if err != nil || cl.ID != pending {
		t.Fatal("guest job", err)
	}
	members, err := accounts.Members(ctx, owner, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.Email == strings.ToLower(email) {
			if err = accounts.ChangeMember(ctx, owner, p, m.ID, access.MemberChange{Role: "removed"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = s.finish(ctx, cl); err != nil {
		t.Fatal(err)
	}
	var status string
	var artifact bool
	if err = pool.QueryRow(ctx, "SELECT status,artifact IS NOT NULL FROM project_jobs WHERE id=$1", pending).Scan(&status, &artifact); err != nil || status != "revoked" || artifact {
		t.Fatal("revoked publication", status, err)
	}
	if _, err = s.State(ctx, guest, p); !errors.Is(err, access.ErrDenied) {
		t.Fatal("revoked notification access")
	}
}

func TestExcelAlarmBoundary(t *testing.T) {
	value := strings.Repeat("a", 32766) + "🌡" + strings.Repeat("b", 16000)
	first, rest := splitAlarm(value)
	if len(first) != 32766 || first+rest != value {
		t.Fatal("alarm JSON split or truncated inside a character")
	}
}
