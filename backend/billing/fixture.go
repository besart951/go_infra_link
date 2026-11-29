package billing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
)

func FixtureState(ctx context.Context, tx pgx.Tx, order string) (Receipt, error) {
	var r Receipt
	err := tx.QueryRow(ctx, `SELECT order_id::text,session_id,customer_id,subscription_id,status,plan,monthly_cents,setup_cents,seats
 FROM fixture_subscriptions WHERE order_id=$1 FOR SHARE`, order).Scan(&r.Order, &r.Session, &r.Customer, &r.Subscription, &r.Status, &r.Terms.Plan, &r.Terms.Monthly, &r.Terms.Setup, &r.Terms.Seats)
	if err != nil {
		return r, err
	}
	rows, err := tx.Query(ctx, "SELECT id,monthly_cents,setup_cents,is_initial,'chf'::text FROM fixture_invoices WHERE order_id=$1 ORDER BY is_initial DESC,id", order)
	if err != nil {
		return r, err
	}
	r.Invoices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Invoice])
	return r, err
}

type FixtureAction struct {
	Action    string `json:"action"`
	Plan      string `json:"plan"`
	Operation string `json:"operationId"`
}

// Simulate changes the independent fixture ledger first. Retrying the operation
// returns its original notification even after a process crash before fulfillment.
func (s Store) Simulate(ctx context.Context, order, buyer string, cmd FixtureAction) (Notice, error) {
	var n Notice
	if len(cmd.Operation) < 16 || len(cmd.Operation) > 128 {
		return n, ErrOrder
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var authorized bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM billing_orders WHERE id::text=$1 AND buyer_hash=$2)", order, access.Digest(buyer)).Scan(&authorized); err != nil {
			return err
		}
		if !authorized {
			return ErrOrder
		}
		var id string
		if err := tx.QueryRow(ctx, "SELECT order_id::text FROM fixture_subscriptions WHERE order_id=$1 FOR UPDATE", order).Scan(&id); err != nil {
			return err
		}
		var previous FixtureAction
		err := tx.QueryRow(ctx, "SELECT notice,command FROM fixture_commands WHERE order_id=$1 AND operation=$2", order, cmd.Operation).Scan(&n, &previous)
		if err == nil {
			if previous != cmd {
				return ErrOrder
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		r, err := FixtureState(ctx, tx, order)
		if err != nil {
			return err
		}
		n = Notice{ID: "evt_fixture_" + rand.Text(), Order: order, Object: r.Subscription, Type: "customer.subscription.updated"}
		switch cmd.Action {
		case "fail", "pay":
			if r.Status != "pending" && r.Status != "failed" {
				return ErrOrder
			}
			n.Object = r.Session
			if cmd.Action == "fail" {
				r.Status = "failed"
				n.Type = "checkout.session.async_payment_failed"
			} else {
				r.Status = "active"
				n.Type = "checkout.session.async_payment_succeeded"
				invoiceID := "in_fixture_" + rand.Text()
				if r.Terms.Plan == "enterprise" {
					n.Type = "invoice.paid"
					n.Object = invoiceID
				}
				if _, err = tx.Exec(ctx, "INSERT INTO fixture_invoices(id,order_id,monthly_cents,setup_cents,is_initial) VALUES($1,$2,$3,$4,true)", invoiceID, order, r.Terms.Monthly, r.Terms.Setup); err != nil {
					return err
				}
			}
		case "renew":
			if r.Status != "active" && r.Status != "past_due" {
				return ErrOrder
			}
			r.Status = "active"
			n.Object = "in_fixture_" + rand.Text()
			n.Type = "invoice.paid"
			if _, err = tx.Exec(ctx, "INSERT INTO fixture_invoices VALUES($1,$2,$3,0,false)", n.Object, order, r.Terms.Monthly); err != nil {
				return err
			}
		case "past_due", "cancel":
			if r.Status != "active" && r.Status != "past_due" {
				return ErrOrder
			}
			r.Status = "past_due"
			if cmd.Action == "cancel" {
				r.Status = "cancelled"
				n.Type = "customer.subscription.deleted"
			}
		case "change_plan":
			p, ok := Find(cmd.Plan)
			if !ok || p.Negotiated || r.Status != "active" {
				return ErrOrder
			}
			r.Terms.Plan, r.Terms.Monthly, r.Terms.Seats = p.ID, p.Monthly, p.Seats
		default:
			return ErrOrder
		}
		if _, err = tx.Exec(ctx, "UPDATE fixture_subscriptions SET status=$2,plan=$3,monthly_cents=$4,seats=$5 WHERE order_id=$1", order, r.Status, r.Terms.Plan, r.Terms.Monthly, r.Terms.Seats); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO fixture_commands(order_id,operation,command,notice) VALUES($1,$2,$3,$4)", order, cmd.Operation, cmd, n)
		return err
	})
	return n, err
}

func SignFixture(n Notice, secret string) ([]byte, string, error) {
	data, err := json.Marshal(map[string]any{"id": n.ID, "object": "event", "type": n.Type, "livemode": false, "api_version": stripe.APIVersion, "created": time.Now().Unix(), "data": map[string]any{"object": map[string]any{"id": n.Object, "metadata": map[string]string{"infralink_order": n.Order}}}})
	if err != nil {
		return nil, "", err
	}
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: data, Secret: secret})
	return data, signed.Header, nil
}
func (s Store) SignedEvent(ctx context.Context, payload []byte, signature, secret string, provider ProviderState) error {
	event, err := webhook.ConstructEvent(payload, signature, secret)
	if err != nil || event.Livemode || event.Data == nil {
		return ErrReceipt
	}
	var object struct {
		ID       string            `json:"id"`
		Metadata map[string]string `json:"metadata"`
	}
	if err = json.Unmarshal(event.Data.Raw, &object); err != nil {
		return ErrReceipt
	}
	return s.Reconcile(ctx, Notice{event.ID, object.Metadata["infralink_order"], object.ID, string(event.Type)}, provider)
}
