package ops

import (
	"context"
	"crypto/rand"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/billing"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
	"testing"
)

func TestSignals(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	id := rand.Text()
	token, err := (access.Store{Pool: pool}).StartSession(ctx, access.Identity{Issuer: "ops", Subject: id, Email: id + "@example.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := (access.Store{Pool: pool}).Workspace(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	var uuid string
	if err = pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&uuid); err != nil {
		t.Fatal(err)
	}
	order, err := (billing.Store{Pool: pool}).StartFixture(ctx, billing.Buyer{Email: id + "@example.test", Company: "Test", RequestID: uuid, Token: rand.Text()}, billing.Offer{Plan: "starter", Monthly: 14900, Seats: 2})
	if err != nil {
		t.Fatal(err)
	}
	_, err = (editor.Store{Pool: pool}).Create(ctx, token, ws.ProjectID, editor.NewRow{Kind: "device", Values: map[string]string{"name": "Monitor", "designation": "M01"}, OperationID: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	// Other packages exercise billing in the same disposable database. Compare both
	// observations against one consistent view of their committed transactions.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	baseline, err := Check(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE project_streams SET cursor=cursor+1 WHERE tenant_id=$1 AND project_id=$2", ws.TenantID, ws.ProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE fixture_subscriptions SET status='failed' WHERE order_id=$1", order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO project_jobs(tenant_id,project_id,actor_id,session_hash,operation_id,kind,request,input_hash,status,finished_at)
 SELECT tenant_id,project_id,person_id,token_hash,'ops-synthetic-failure','handoff','{}','x','failed',now() FROM sessions WHERE token_hash=$1`, access.Digest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO project_jobs(tenant_id,project_id,actor_id,session_hash,operation_id,kind,request,input_hash,created_at)
 SELECT tenant_id,project_id,person_id,token_hash,'ops-synthetic-delay','handoff','{}','x',now()-interval '10 minutes' FROM sessions WHERE token_hash=$1`, access.Digest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE editor_changes SET occurred_at=now()-interval '1 minute' WHERE project_id=$1 AND tenant_id=$2", ws.ProjectID, ws.TenantID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO editor_presence(tenant_id,project_id,session_hash,expires_at) VALUES($1,$2,$3,now()+interval '10 seconds')", ws.TenantID, ws.ProjectID, access.Digest(token)); err != nil {
		t.Fatal(err)
	}
	after, err := Check(ctx, tx)
	if err != nil || after.StalledStreams <= baseline.StalledStreams || after.DelayedJobs <= baseline.DelayedJobs || after.FailedJobs <= baseline.FailedJobs || after.JournalGaps <= baseline.JournalGaps || after.BillingDifferences <= baseline.BillingDifferences {
		t.Fatalf("baseline %+v observed %+v %v", baseline, after, err)
	}
}
