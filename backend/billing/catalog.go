// Package billing reconciles paid company subscriptions independently of project roles.
package billing

import "errors"

type Plan struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Monthly    int64  `json:"monthlyCents"`
	Seats      int    `json:"seats"`
	Negotiated bool   `json:"negotiated"`
}

var catalog = []Plan{
	{"starter", "Starter", 14900, 2, false},
	{"professional", "Professional", 34900, 5, false},
	{"business", "Business", 74900, 15, false},
	{"enterprise", "Enterprise", 199000, 0, true},
}
var ErrOrder = errors.New("invalid_order")
var ErrReceipt = errors.New("invalid_receipt")
var ErrUnavailable = errors.New("billing_unavailable")

func Plans() []Plan { return append([]Plan(nil), catalog...) }
func Find(id string) (Plan, bool) {
	for _, p := range catalog {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

// Offer stores the specific agreed price and capacity for this purchase.
// All amounts are CHF cents. Enterprise terms come from a trusted sales offer.
type Offer struct {
	Plan           string
	Monthly, Setup int64
	Seats          int
}

func (o Offer) valid() bool {
	p, ok := Find(o.Plan)
	if !ok || o.Setup < 0 || o.Monthly < 0 || o.Seats < 1 {
		return false
	}
	if p.Negotiated {
		return o.Monthly >= p.Monthly
	}
	return o.Monthly == p.Monthly && o.Seats == p.Seats
}
