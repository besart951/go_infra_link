package ops

import (
	"context"
	"crypto/rand"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/billing"
	"github.com/besart951/go_infra_link/backend/testdb"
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
	tx, err := pool.Begin(ctx)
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
	after, err := Check(ctx, tx)
	if err != nil || after.FailedJobs <= baseline.FailedJobs || after.JournalGaps <= baseline.JournalGaps || after.BillingDifferences <= baseline.BillingDifferences {
		t.Fatalf("baseline %+v observed %+v %v", baseline, after, err)
	}
}
