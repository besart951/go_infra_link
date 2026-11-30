package editor

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
)

func TestRestoredDraftReconcilesCanonicalDisjointFields(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	token, ws := editorTestSession(t, access.Store{Pool: pool})
	device, err := store.Create(ctx, token, ws.ProjectID, NewRow{Kind: "device", Values: map[string]string{"designation": "RE-01", "name": "Alter Name"}, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}

	var peer string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "INSERT INTO projects(tenant_id,id,name) VALUES($1,gen_random_uuid(),'Peer-Projekt') RETURNING id::text", ws.TenantID).Scan(&peer); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_members(tenant_id,project_id,person_id,role)
            SELECT tenant_id,$1,person_id,'owner' FROM sessions WHERE token_hash=$2`, peer, access.Digest(token)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO device_project_overrides(tenant_id,project_id,device_id,direct) VALUES($1,$2,$3,true)", ws.TenantID, peer, device.Row.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tag, err := store.Save(ctx, token, peer, Edit{RowID: device.Row.ID, Field: "designation", Value: "RE-02", ExpectedRevision: device.Row.Revision, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}

	var conflict Conflict
	stale := RowDraft{ID: device.Row.ID, ExpectedRevision: device.Row.Revision, Values: map[string]string{"name": "Offline-Entwurf"}}
	if _, err = store.SaveBatch(ctx, token, ws.ProjectID, Batch{OperationID: "00000000-0000-4000-8000-000000000021", Rows: []RowDraft{stale}}); !errors.As(err, &conflict) {
		t.Fatalf("strict stale revision accepted: %v", err)
	}
	stale.Reconcile = true
	merged, err := store.SaveBatch(ctx, token, ws.ProjectID, Batch{OperationID: "00000000-0000-4000-8000-000000000022", Rows: []RowDraft{stale}})
	if err != nil || len(merged.Changes) != 1 {
		t.Fatalf("disjoint restore failed: %+v %v", merged, err)
	}
	row := merged.Changes[0].Row
	if row.Revision != tag.Row.Revision+1 || row.Values["name"] != "Offline-Entwurf" || row.Values["designation"] != "RE-02" {
		t.Fatalf("both canonical edits must survive: %+v", row)
	}

	stale.Values["name"] = "Konkurrierender Offline-Entwurf"
	if _, err = store.SaveBatch(ctx, token, peer, Batch{OperationID: "00000000-0000-4000-8000-000000000023", Rows: []RowDraft{stale}}); !errors.As(err, &conflict) || conflict.Current.Values["name"] != "Offline-Entwurf" {
		t.Fatalf("same-field write must be a conflict: %+v %v", conflict, err)
	}

	// A metadata-only change can advance the physical revision without adding
	// a row edit to the journal. Never infer non-overlap across such a gap.
	if _, err = pool.Exec(ctx, "UPDATE editor_rows SET revision=revision+1 WHERE tenant_id=$1 AND project_id=$2 AND id=$3", ws.TenantID, ws.ProjectID, row.ID); err != nil {
		t.Fatal(err)
	}
	stale.ExpectedRevision = row.Revision
	if _, err = store.SaveBatch(ctx, token, peer, Batch{OperationID: "00000000-0000-4000-8000-000000000024", Rows: []RowDraft{stale}}); !errors.As(err, &conflict) {
		t.Fatalf("unproven revision gap accepted: %v", err)
	}
}
