package billing

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPriceCatalog(t *testing.T) {
	want := []int64{14900, 34900, 74900, 199000}
	seats := []int{2, 5, 15, 0}
	for i, p := range Plans() {
		if p.Monthly != want[i] || p.Seats != seats[i] || p.Negotiated != (i == 3) {
			t.Fatalf("plan %+v", p)
		}
	}
}
func TestFixtureFulfillmentAndCapacity(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	store := Store{pool}
	accounts := access.Store{Pool: pool}
	key := FixtureKey(rand.Text())
	uuid := func() string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	email := rand.Text() + "@example.test"
	buyer := Buyer{email, "Planung AG", uuid(), rand.Text()}
	offer := Offer{"starter", 14900, 25000, 2}
	o, err := store.StartFixture(ctx, buyer, offer)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := store.StartFixture(ctx, buyer, offer)
	if err != nil || duplicate.ID != o.ID {
		t.Fatal("duplicate checkout", err)
	}
	bad := buyer
	bad.Token = rand.Text()
	if _, err = store.StartFixture(ctx, bad, offer); !errors.Is(err, ErrOrder) {
		t.Fatal("foreign checkout")
	}
	event := func(id string, cmd FixtureAction) Notice {
		t.Helper()
		n, err := store.Simulate(ctx, id, buyer.Token, cmd)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	notify := func(n Notice) {
		t.Helper()
		payload, signature, err := SignFixture(n, key)
		if err != nil {
			t.Fatal(err)
		}
		if err = store.SignedEvent(ctx, payload, signature, key, FixtureState); err != nil {
			t.Fatal(err)
		}
	}
	current := func() Order {
		t.Helper()
		o, err := store.Order(ctx, o.ID, buyer.Token)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	fail := event(o.ID, FixtureAction{"fail", "", uuid()})
	notify(fail)
	if r := current(); r.Status != "failed" || r.Tenant != "" {
		t.Fatal("failed payment fulfilled")
	}
	cmd := FixtureAction{"pay", "", uuid()}
	pay := event(o.ID, cmd)
	if again := event(o.ID, cmd); again != pay {
		t.Fatal("replayed payment changed notification")
	}
	body, sig, _ := SignFixture(pay, key)
	if err = store.SignedEvent(ctx, body, sig+"x", key, FixtureState); !errors.Is(err, ErrReceipt) {
		t.Fatal("unsigned payment")
	}
	forged := pay
	forged.Object = "cs_test_unknown"
	if err = store.Reconcile(ctx, forged, FixtureState); !errors.Is(err, ErrReceipt) {
		t.Fatal("cross-order source")
	}
	if err = store.Reconcile(ctx, pay, func(ctx context.Context, tx pgx.Tx, id string) (Receipt, error) {
		r, e := FixtureState(ctx, tx, id)
		r.Invoices[0].Currency = "eur"
		return r, e
	}); !errors.Is(err, ErrReceipt) {
		t.Fatal("wrong currency")
	}
	if current().Tenant != "" {
		t.Fatal("failed transaction published company")
	}
	if err := (Store{pool}).Recover(ctx, key); err != nil {
		t.Fatal("restart recovery", err)
	}
	notify(pay)
	notify(fail)
	notify(pay)
	paid := current()
	if paid.Tenant == "" || paid.Status != "active" {
		t.Fatal("initial checkout")
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM company_subscriptions WHERE order_id=$1", o.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate subscription")
	}
	owner, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: rand.Text(), Email: email}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil || ws.TenantID != paid.Tenant || len(ws.Projects) != 1 {
		t.Fatal("paid first project", err)
	}
	project := ws.Projects[0].ID
	var users [2]access.Identity
	var invites [2]string
	var sessions [2]string
	var errs [2]error
	for i := range 2 {
		id := rand.Text()
		users[i] = access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}
		invites[i], _, err = accounts.Invite(ctx, owner, project, users[i].Email, "editor")
		if err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sessions[i], errs[i] = accounts.StartSession(ctx, users[i], access.Digest(invites[i]))
		}()
	}
	wg.Wait()
	winner := 0
	if errs[0] != nil {
		winner = 1
	}
	var pe *pgconn.PgError
	if errs[winner] != nil || !errors.As(errs[1-winner], &pe) || pe.Message != "seat_limit" {
		t.Fatalf("last seat: %v", errs)
	}
	applyAction := func(action, plan string) { t.Helper(); notify(event(o.ID, FixtureAction{action, plan, uuid()})) }
	applyAction("change_plan", "professional")
	third, err := accounts.StartSession(ctx, users[1-winner], access.Digest(invites[1-winner]))
	if err != nil {
		t.Fatal(err)
	}
	members, err := accounts.Members(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range members {
		if m.Role == "editor" {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) != 2 {
		t.Fatal("expected two editors")
	}
	for _, role := range []string{"reader", "editor"} {
		var parallel [2]error
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				parallel[i] = accounts.ChangeMember(ctx, owner, project, ids[i], access.MemberChange{Role: role})
			}()
		}
		wg.Wait()
		if parallel[0] != nil || parallel[1] != nil {
			t.Fatalf("parallel roles %v", parallel)
		}
	}
	applyAction("change_plan", "starter")
	capacity := func(want, used int) {
		t.Helper()
		var cap, seats int
		err := pool.QueryRow(ctx, "SELECT seat_limit,(SELECT count(*) FROM edit_seats WHERE tenant_id=s.tenant_id) FROM company_subscriptions s WHERE tenant_id=$1", paid.Tenant).Scan(&cap, &seats)
		if err != nil || cap != want || seats != used {
			t.Fatalf("capacity %d/%d: %v", seats, cap, err)
		}
	}
	capacity(2, 3)
	accessState := func(token string, writable bool) {
		t.Helper()
		snap, err := (editor.Store{Pool: pool}).Snapshot(ctx, token, project)
		if err != nil || snap.CanWrite != writable {
			t.Fatalf("write entitlement: %v %+v", err, snap)
		}
	}
	accessState(third, true)
	applyAction("past_due", "")
	accessState(owner, false)
	if _, err = (editor.Store{Pool: pool}).Create(ctx, owner, project, editor.NewRow{Kind: "device", Values: map[string]string{"name": "Fühler", "designation": "R01"}, OperationID: uuid()}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("overdue mutation")
	}
	applyAction("renew", "")
	accessState(owner, true)
	applyAction("cancel", "")
	accessState(third, false)
	var bills int
	var setup, monthly int64
	if err = pool.QueryRow(ctx, "SELECT count(*),sum(setup_cents),sum(monthly_cents) FROM billing_invoices WHERE order_id=$1", o.ID).Scan(&bills, &setup, &monthly); err != nil || bills != 2 || setup != 25000 || monthly != 29800 {
		t.Fatal("invoice lines", err, bills, setup, monthly)
	}
	// Enterprise has an agreed monthly invoice and a negotiated seat count.
	enterpriseBuyer := Buyer{rand.Text() + "@example.test", "Grossplanung", uuid(), buyer.Token}
	enterprise, err := store.StartFixture(ctx, enterpriseBuyer, Offer{"enterprise", 240000, 50000, 30})
	if err != nil {
		t.Fatal(err)
	}
	np := event(enterprise.ID, FixtureAction{"pay", "", uuid()})
	if np.Type != "invoice.paid" {
		t.Fatal("enterprise requires invoice confirmation")
	}
	notify(np)
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM company_subscriptions WHERE order_id=$1 AND seat_limit=30 AND monthly_cents=240000 AND status='active'", enterprise.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("enterprise contract", err)
	}
	cross := pay
	cross.Order = enterprise.ID
	if err = store.Reconcile(ctx, cross, FixtureState); !errors.Is(err, ErrReceipt) {
		t.Fatal("foreign subscription", err)
	}
}
