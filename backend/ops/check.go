// Package ops produces aggregate signals without customer or project identifiers.
package ops

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type Query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}
type Signals struct {
	FailedJobs         int `json:"failedJobs"`
	ExpiredJobs        int `json:"expiredJobLeases"`
	JournalGaps        int `json:"eventGaps"`
	BillingDifferences int `json:"billingDifferences"`
}

func Check(ctx context.Context, q Query) (Signals, error) {
	var s Signals
	err := q.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM project_jobs WHERE status='failed' AND finished_at>now()-interval '1 hour'),
 (SELECT count(*) FROM project_jobs WHERE status='running' AND lease_until<now()),
 (SELECT count(*) FROM project_streams s LEFT JOIN (SELECT tenant_id,project_id,count(*) AS total,max(cursor) AS highest FROM editor_changes GROUP BY tenant_id,project_id) c USING(tenant_id,project_id)
  WHERE s.cursor<>coalesce(c.highest,0) OR s.cursor<>coalesce(c.total,0)),
 (SELECT count(*) FROM fixture_subscriptions f JOIN billing_orders o ON f.order_id=o.id LEFT JOIN company_subscriptions s ON s.order_id=o.id
  WHERE f.status<>o.status OR (o.tenant_id IS NOT NULL AND (s.order_id IS NULL OR s.seat_limit<>f.seats OR s.plan<>f.plan OR s.status<>f.status))
  OR EXISTS(SELECT 1 FROM fixture_invoices i LEFT JOIN billing_invoices b ON b.id=i.id WHERE i.order_id=o.id AND (b.id IS NULL OR i.monthly_cents<>b.monthly_cents OR i.setup_cents<>b.setup_cents)))`).Scan(&s.FailedJobs, &s.ExpiredJobs, &s.JournalGaps, &s.BillingDifferences)
	return s, err
}
