package jobs

import (
	"crypto/rand"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

func TestImportOriginalWorkbookPreservesEngineeringFields(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	subject := rand.Text()
	token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: subject, Email: subject + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	ed := editor.Store{Pool: pool}
	device, err := ed.Create(ctx, token, ws.ProjectID, editor.NewRow{Kind: "device", Values: map[string]string{"designation": "WK01", "name": "Temperatur", "supplier": "Bestand AG"}, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	book := excelize.NewFile()
	defer book.Close()
	if err = book.SetSheetName("Sheet1", "Projekt"); err != nil {
		t.Fatal(err)
	}
	if err = put(book, "Projekt", 1, []string{"InfraLink 1", ws.TenantID, ws.ProjectID}); err != nil {
		t.Fatal(err)
	}
	if _, err = book.NewSheet("Geräte"); err != nil {
		t.Fatal(err)
	}
	if err = put(book, "Geräte", 1, columns); err != nil {
		t.Fatal(err)
	}
	if err = put(book, "Geräte", 2, []string{device.Row.ID, "device", "", "1", "WK01", "Temperatur Zuluft"}); err != nil {
		t.Fatal(err)
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, ws.ProjectID)
		if err != nil {
			return err
		}
		return importBook(ctx, tx, access.Digest(token), a, rand.Text(), buf.Bytes())
	})
	if err != nil {
		t.Fatal(err)
	}
	var name, supplier string
	err = pool.QueryRow(ctx, "SELECT fields->>'name',fields->>'supplier' FROM editor_rows WHERE tenant_id=$1 AND id=$2", ws.TenantID, device.Row.ID).Scan(&name, &supplier)
	if err != nil || name != "Temperatur Zuluft" || supplier != "Bestand AG" {
		t.Fatalf("legacy workbook: %q %q %v", name, supplier, err)
	}
}
