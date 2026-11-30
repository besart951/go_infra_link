package profiles

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestVersionedProjectReportAndDraftPreview(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	reports := Store{Pool: pool}
	issuer := rand.Text()
	login := func(name string, invite []byte) (string, access.Workspace) {
		t.Helper()
		token, err := accounts.StartSession(ctx, access.Identity{Issuer: issuer, Subject: name, Email: name + issuer + "@example.test"}, invite)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := accounts.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, ws
	}
	owner, ws := login("owner", nil)
	foreign, other := login("foreign", nil)
	if _, err := reports.Report(ctx, owner, other.ProjectID, ETH); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("foreign project report: %v", err)
	}
	if _, err := reports.draftTemplate(ctx, foreign, ws.ProjectID, ETH, "raumtemperatur", "1"); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("foreign project template: %v", err)
	}
	report, err := reports.Report(ctx, owner, ws.ProjectID, ETH)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Choices) != 2 || len(report.Profile.Templates) != 2 || len(report.Groups) != 2 ||
		report.Groups[0].Name != "Demo-Heizung" || report.Points != 2 ||
		len(report.Findings) != 2 || !report.CanWrite {
		t.Fatalf("demo project %v", report)
	}
	plan := planning.Store{Pool: pool}
	second, err := plan.Change(ctx, owner, ws.ProjectID, planning.Change{Action: "project.create", Name: "Bauabschnitt Ost", Operation: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	ownRows, err := (editor.Store{Pool: pool}).Snapshot(ctx, owner, ws.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	var t01 editor.Row
	for _, row := range ownRows.Rows {
		if row.Values["designation"] == "T01" {
			t01 = row
			break
		}
	}
	if _, err = plan.DeviceLink(ctx, owner, ws.ProjectID, planning.Change{Action: "device.link", ID: t01.ID, Revision: t01.Revision, Project: second.ID, Operation: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	shared, err := reports.Report(ctx, owner, second.ID, ETH)
	if err != nil || shared.Points != 2 || shared.Devices != 1 || len(shared.Groups) != 1 || shared.Groups[0].ID != "unassigned" {
		t.Fatalf("second-project report must mask the hidden source system: %v %+v", err, shared)
	}
	if _, err = reports.Report(ctx, foreign, second.ID, ETH); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("second-company reader reached linked data: %v", err)
	}
	if _, err = reports.Report(ctx, owner, ws.ProjectID, "future-v2"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown profile: %v", err)
	}
	secret, _, err := accounts.Invite(ctx, owner, ws.ProjectID, "reader"+issuer+"@example.test", "reader")
	if err != nil {
		t.Fatal(err)
	}
	reader, _ := login("reader", access.Digest(secret))
	readerReport, err := reports.Report(ctx, reader, ws.ProjectID, KBOB)
	if err != nil || readerReport.CanWrite || readerReport.Points != 2 {
		t.Fatalf("report read: %v %+v", err, readerReport)
	}
	if _, err = reports.draftTemplate(ctx, reader, ws.ProjectID, ETH, "ventilator", "1"); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("reader draft: %v", err)
	}

	template, err := reports.draftTemplate(ctx, owner, ws.ProjectID, ETH, "ventilator", "1")
	if err != nil || template.Revision != 1 || len(template.Children) != 2 {
		t.Fatalf("template version: %v %+v", err, template)
	}
	if _, err = reports.draftTemplate(ctx, owner, ws.ProjectID, ETH, "ventilator", "2"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown draft version: %v", err)
	}
	var rows int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM editor_rows WHERE tenant_id=$1 AND project_id=$2", ws.TenantID, ws.ProjectID).Scan(&rows); err != nil || rows != 4 {
		t.Fatalf("preview writes to editor: %v (%d rows)", err, rows)
	}
}

func TestTechnicalChecksAndPointExport(t *testing.T) {
	equipmentData := data{
		facilities: []facility{{id: "system", kind: "system", name: "=gefährliche Zelle"}, {id: "as", kind: "controller", name: "AS", address: "192.0.2.3", subnet: "255.255.9.0"}},
		devices:    []equipment{{id: "m", system: "system", fields: map[string]string{"designation": " M01", "name": "+Ventilator"}}},
		points: map[string][]equipment{"m": {
			{id: "p", fields: map[string]string{"fixedText": "  =1+1", "softwareType": "BI", "softwareNumber": "1", "hardwareType": "DO", "hardwareQuantity": "0", "gmsVisible": "false"}},
		}},
	}
	profile, _ := lookup(ETH)
	eth := Report{Profile: profile}
	eth.evaluate(equipmentData)
	if len(eth.Findings) != 3 || eth.Findings[0].Rule != "as-address" || eth.Findings[0].NodeID != "as" ||
		eth.Findings[1].Rule != "io-documentation" || eth.Findings[2].Rule != "electric-documentation" {
		t.Fatalf("engineering checks: %+v", eth.Findings)
	}
	profile, _ = lookup(KBOB)
	kbob := Report{Profile: profile}
	kbob.evaluate(equipmentData)
	if len(kbob.Findings) != 2 || kbob.Findings[0].Rule != "device-location" ||
		kbob.Findings[1].Rule != "state-text" || kbob.Findings[1].SystemID != "system" {
		t.Fatalf("KBOB checks: %+v", kbob.Findings)
	}
	var csv strings.Builder
	if err := writePointCSV(&csv, eth); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"Anlagen-ID", "'=gefährliche Zelle", "'+Ventilator", "'  =1+1", "BI;1;DO;0;Nein"} {
		if !strings.Contains(csv.String(), value) {
			t.Fatalf("CSV missing %q: %s", value, csv.String())
		}
	}
}
