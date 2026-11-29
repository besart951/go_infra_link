package billing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
)

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrOrder) {
		auth.JSON(w, 422, map[string]string{"code": "invalid_order"})
		return
	}
	if errors.Is(err, ErrReceipt) {
		auth.JSON(w, 400, map[string]string{"code": "invalid_receipt"})
		return
	}
	auth.Failure(w, err)
}
func buyerToken(r *http.Request) string {
	cookie, err := r.Cookie("infralink_fixture_buyer")
	if err != nil {
		return ""
	}
	return cookie.Value
}
func (s Store) Routes(mux *http.ServeMux, identity *auth.App, fixture bool, signingKey string) {
	mux.HandleFunc("GET /api/billing/plans", func(w http.ResponseWriter, r *http.Request) {
		auth.JSON(w, 200, map[string]any{"plans": Plans(), "fixture": fixture})
	})
	if !fixture || len(signingKey) < 24 {
		return
	}
	// All simulator routes require the isolated loopback stack, its browser origin
	// and an order-bound HttpOnly cookie. No external payment request is made.
	mux.HandleFunc("POST /api/billing/orders", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email   string `json:"email"`
			Company string `json:"company"`
			Plan    string `json:"plan"`
			Request string `json:"requestId"`
		}
		if err := auth.Decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		p, ok := Find(req.Plan)
		if !ok {
			fail(w, ErrOrder)
			return
		}
		// This is an agreed offer for the simulator, expressed in CHF cents.
		offer := Offer{Plan: p.ID, Monthly: p.Monthly, Setup: 25000, Seats: p.Seats}
		if p.Negotiated {
			offer.Monthly = 240000
			offer.Seats = 30
		}
		buyer := buyerToken(r)
		if buyer == "" {
			buyer = rand.Text()
			http.SetCookie(w, &http.Cookie{Name: "infralink_fixture_buyer", Value: buyer, Path: "/api/billing", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
		}
		o, err := s.StartFixture(r.Context(), Buyer{req.Email, req.Company, req.Request, buyer}, offer)
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 201, o)
	}))
	mux.HandleFunc("GET /api/billing/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Order(r.Context(), r.PathValue("id"), buyerToken(r))
		if err != nil {
			fail(w, err)
			return
		}
		rows, err := s.Pool.Query(r.Context(), "SELECT id,monthly_cents,setup_cents,is_initial,currency FROM billing_invoices WHERE order_id=$1 ORDER BY paid_at,id", o.ID)
		if err != nil {
			fail(w, err)
			return
		}
		invoices, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Invoice])
		if err != nil {
			fail(w, err)
			return
		}
		var plan string
		var monthly int64
		var seats int
		if err = s.Pool.QueryRow(r.Context(), "SELECT plan,monthly_cents,seats FROM fixture_subscriptions WHERE order_id=$1", o.ID).Scan(&plan, &monthly, &seats); err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, map[string]any{"order": o, "invoices": invoices, "subscription": map[string]any{"plan": plan, "monthlyCents": monthly, "seats": seats}})
	})
	mux.HandleFunc("POST /api/billing/orders/{id}/simulate", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var cmd FixtureAction
		if err := auth.Decode(w, r, &cmd); err != nil {
			fail(w, err)
			return
		}
		n, err := s.Simulate(r.Context(), r.PathValue("id"), buyerToken(r), cmd)
		if err != nil {
			fail(w, err)
			return
		}
		body, sig, err := SignFixture(n, signingKey)
		if err == nil {
			err = s.SignedEvent(r.Context(), body, sig, signingKey, FixtureState)
		}
		if err != nil {
			fail(w, err)
			return
		}
		o, err := s.Order(r.Context(), n.Order, buyerToken(r))
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, o)
	}))
	mux.HandleFunc("POST /api/billing/webhook", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			fail(w, ErrReceipt)
			return
		}
		if err = s.SignedEvent(r.Context(), body, r.Header.Get("Stripe-Signature"), signingKey, FixtureState); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /api/billing/company", func(w http.ResponseWriter, r *http.Request) {

		var plan, status string
		var seats, occupied int
		var monthly int64
		err := s.Pool.QueryRow(r.Context(), `SELECT sub.plan,sub.status,sub.seat_limit,sub.monthly_cents,(SELECT count(*) FROM edit_seats WHERE tenant_id=sub.tenant_id)
   FROM company_subscriptions sub JOIN sessions sess ON sess.tenant_id=sub.tenant_id JOIN memberships m ON (m.tenant_id,m.person_id)=(sess.tenant_id,sess.person_id)
   JOIN customer_starts c ON c.tenant_id=sub.tenant_id AND c.claimed_by=sess.person_id
   WHERE sess.token_hash=$1 AND sess.expires_at>now()`, access.Digest(identity.Session(r))).Scan(&plan, &status, &seats, &monthly, &occupied)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				fail(w, access.ErrDenied)
			} else {
				fail(w, err)
			}
			return
		}
		auth.JSON(w, 200, map[string]any{"plan": plan, "status": status, "seats": seats, "occupied": occupied, "monthlyCents": monthly})
	})
}

// Derive a disposable signing key from a separate random stack secret, never from a browser credential.
func FixtureKey(seed string) string {
	if seed == "" {
		return ""
	}
	h := sha256.Sum256([]byte("infralink-local-webhook/" + seed))
	return "whsec_" + hex.EncodeToString(h[:])
}
