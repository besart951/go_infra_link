package transfer

import (
	"crypto/rand"
	"encoding/json"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestV4ArchiveRestoresOriginalRowsAndCatalogDefaults(t *testing.T) {
	ctx := t.Context()
	base := testdb.Open(t)
	src, dst := isolated(t, base), isolated(t, base)
	accounts := access.Store{Pool: src}
	subject := rand.Text()
	token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: subject, Email: subject + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := Export(ctx, src, ws.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	archive.Version = 4
	delete(archive.Tables, "editor_batch_receipts")
	for i, raw := range archive.Tables["planning_catalog"] {
		var row map[string]json.RawMessage
		if err = json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		delete(row, "metadata")
		archive.Tables["planning_catalog"][i], err = json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
	}
	archive.Digest, err = checksum(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err = Import(ctx, dst, ws.TenantID, archive, ""); err != nil {
		t.Fatal(err)
	}
	after, err := Export(ctx, dst, ws.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := Export(ctx, src, ws.TenantID)
	if err != nil || after.Digest != expected.Digest {
		t.Fatal("existing IDs, scope, catalogue and device values must survive the archive upgrade", err)
	}
}
