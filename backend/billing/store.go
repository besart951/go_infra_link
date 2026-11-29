package billing

import (
	"context"
	"crypto/rand"
	"errors"
	"net/mail"
	"strings"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }
type Order struct {
	ID      string `json:"id"`
	Company string `json:"company"`
	Email   string `json:"email"`
	Plan    string `json:"plan"`
	Monthly int64  `json:"monthlyCents"`
	Setup   int64  `json:"setupCents"`
	Seats   int    `json:"seats"`
	Status  string `json:"status"`
	Tenant  string `json:"tenantId"`
}

const orderColumns = "id::text,company,email,plan,monthly_cents,setup_cents,seats,status,coalesce(tenant_id::text,'')"

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Company, &o.Email, &o.Plan, &o.Monthly, &o.Setup, &o.Seats, &o.Status, &o.Tenant)
	return o, err
}

type Buyer struct{ Email, Company, RequestID, Token string }

func (s Store) StartFixture(ctx context.Context, b Buyer, offer Offer) (Order, error) {
	var o Order
	email := strings.ToLower(strings.TrimSpace(b.Email))
	a, err := mail.ParseAddress(email)
	var requestID pgtype.UUID
	if requestID.Scan(b.RequestID) != nil {
		return o, ErrOrder
	}
	if err != nil || a.Address != email || len(email) > 254 || !offer.valid() || len(b.Token) < 20 || strings.TrimSpace(b.Company) == "" || len(b.Company) > 180 || len(b.RequestID) != 36 {
		return o, ErrOrder
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		// The idempotency key is scoped to this browser's order and original terms.
		o, err = scanOrder(tx.QueryRow(ctx, `INSERT INTO billing_orders(request_id,buyer_hash,email,company,plan,monthly_cents,setup_cents,seats)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (request_id) DO UPDATE SET request_id=excluded.request_id
   WHERE billing_orders.buyer_hash=excluded.buyer_hash AND billing_orders.email=excluded.email AND billing_orders.company=excluded.company
     AND billing_orders.plan=excluded.plan AND billing_orders.monthly_cents=excluded.monthly_cents AND billing_orders.seats=excluded.seats AND billing_orders.setup_cents=excluded.setup_cents RETURNING `+orderColumns, b.RequestID, access.Digest(b.Token), email, b.Company, offer.Plan, offer.Monthly, offer.Setup, offer.Seats))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOrder
		}
		if err != nil {
			return err
		}
		session, customer, subscription := "cs_test_"+rand.Text(), "cus_fixture_"+rand.Text(), "sub_fixture_"+rand.Text()
		if _, err = tx.Exec(ctx, `INSERT INTO fixture_subscriptions(order_id,session_id,customer_id,subscription_id,plan,monthly_cents,setup_cents,seats)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(order_id) DO NOTHING`, o.ID, session, customer, subscription, offer.Plan, offer.Monthly, offer.Setup, offer.Seats); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE billing_orders o SET session_id=f.session_id,customer_id=f.customer_id,subscription_id=f.subscription_id
     FROM fixture_subscriptions f WHERE o.id=$1 AND f.order_id=o.id AND o.session_id IS NULL`, o.ID)
		return err
	})
	return o, err
}
func (s Store) Order(ctx context.Context, id, buyer string) (Order, error) {
	o, err := scanOrder(s.Pool.QueryRow(ctx, "SELECT "+orderColumns+" FROM billing_orders WHERE id::text=$1 AND buyer_hash=$2", id, access.Digest(buyer)))
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrOrder
	}
	return o, err
}

type Invoice struct {
	ID       string `json:"id"`
	Monthly  int64  `json:"monthlyCents"`
	Setup    int64  `json:"setupCents"`
	First    bool   `json:"initial"`
	Currency string `json:"currency"`
}
type Receipt struct {
	Order, Session, Customer, Subscription, Status string
	Terms                                          Offer
	Invoices                                       []Invoice
}
type Notice struct{ ID, Order, Object, Type string }

// ProviderState reads the current payment-provider state; an event is a wake-up
// signal, not an instruction to grant access. Loads are serialized per order.
type ProviderState func(context.Context, pgx.Tx, string) (Receipt, error)

func (s Store) Reconcile(ctx context.Context, n Notice, provider ProviderState) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var session, customer, sub string
		err := tx.QueryRow(ctx, "SELECT session_id,customer_id,subscription_id FROM billing_orders WHERE id::text=$1 FOR UPDATE", n.Order).Scan(&session, &customer, &sub)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReceipt
		}
		if err != nil {
			return err
		}
		current, err := provider(ctx, tx, n.Order)
		if err != nil {
			return err
		}
		if current.Order != n.Order || current.Session != session || current.Customer != customer || current.Subscription != sub || !current.Terms.valid() {
			return ErrReceipt
		}
		validObject := false
		switch n.Type {
		case "checkout.session.completed", "checkout.session.async_payment_succeeded", "checkout.session.async_payment_failed":
			validObject = n.Object == session
		case "customer.subscription.updated", "customer.subscription.deleted":
			validObject = n.Object == sub
		case "invoice.paid":
			for _, invoice := range current.Invoices {
				if invoice.ID == n.Object {
					validObject = true
					break
				}
			}
		}
		if !validObject || n.ID == "" {
			return ErrReceipt
		}
		var seenOrder string
		err = tx.QueryRow(ctx, "INSERT INTO billing_events(id,order_id) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET id=excluded.id RETURNING order_id::text", n.ID, n.Order).Scan(&seenOrder)
		if err != nil {
			return err
		}
		if seenOrder != n.Order {
			return ErrReceipt
		}
		o, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM billing_orders WHERE id=$1", n.Order))
		if err != nil {
			return err
		}
		return apply(ctx, tx, o, current)
	})
}

func apply(ctx context.Context, tx pgx.Tx, o Order, r Receipt) error {
	switch r.Status {
	case "pending", "failed", "active", "past_due", "cancelled":
	default:
		return ErrReceipt
	}
	paid := false
	for _, i := range r.Invoices {
		if i.Currency != "chf" || i.Monthly < 1 || i.Setup < 0 || i.ID == "" {
			return ErrReceipt
		}
		if i.First {
			if paid || i.Monthly != o.Monthly || i.Setup != o.Setup {
				return ErrReceipt
			}
			paid = true
		} else if i.Setup != 0 {
			return ErrReceipt
		}
		tag, err := tx.Exec(ctx, `INSERT INTO billing_invoices(id,order_id,currency,monthly_cents,setup_cents,is_initial)
    VALUES($1,$2,'chf',$3,$4,$5) ON CONFLICT(id) DO UPDATE SET id=excluded.id
    WHERE billing_invoices.order_id=excluded.order_id AND billing_invoices.monthly_cents=excluded.monthly_cents AND billing_invoices.setup_cents=excluded.setup_cents AND billing_invoices.is_initial=excluded.is_initial`, i.ID, o.ID, i.Monthly, i.Setup, i.First)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrReceipt
		}
	}
	if !paid {
		if o.Tenant != "" || r.Status == "active" || r.Status == "past_due" {
			return ErrReceipt
		}
	} else {
		if r.Status == "pending" || r.Status == "failed" {
			return ErrReceipt
		}
		if o.Tenant == "" {
			dest, err := access.ProvisionCustomer(ctx, tx, access.CustomerStart{Reference: "order/" + o.ID, Email: o.Email, Company: o.Company, Project: "Erstes Projekt"})
			if err != nil {
				return err
			}
			o.Tenant = dest.Tenant
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_subscriptions(tenant_id,order_id,plan,monthly_cents,seat_limit,status) VALUES($1,$2,$3,$4,$5,$6)
   ON CONFLICT(tenant_id) DO UPDATE SET plan=excluded.plan,monthly_cents=excluded.monthly_cents,seat_limit=excluded.seat_limit,status=excluded.status`, o.Tenant, o.ID, r.Terms.Plan, r.Terms.Monthly, r.Terms.Seats, r.Status); err != nil {
			return err
		}
		// A verified customer may already exist when payment is confirmed.
		if _, err := tx.Exec(ctx, `INSERT INTO edit_seats(tenant_id,person_id) SELECT DISTINCT tenant_id,person_id FROM project_members WHERE tenant_id=$1 AND role IN ('owner','editor') ON CONFLICT DO NOTHING`, o.Tenant); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE billing_orders SET status=$2,tenant_id=NULLIF($3,'')::uuid WHERE id=$1", o.ID, r.Status, o.Tenant)
	return err
}
