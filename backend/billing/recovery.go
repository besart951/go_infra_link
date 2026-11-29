package billing

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Recover replays committed fixture commands which did not reach fulfillment.
// Concurrent reconcilers converge through the order and invoice constraints.
func (s Store) Recover(ctx context.Context, key string) error {
	rows, err := s.Pool.Query(ctx, `SELECT c.notice FROM fixture_commands c LEFT JOIN billing_events b ON b.id=c.notice->>'ID'
   WHERE b.id IS NULL ORDER BY c.order_id,c.operation LIMIT 64`)
	if err != nil {
		return err
	}
	notices, err := pgx.CollectRows(rows, pgx.RowTo[Notice])
	if err != nil {
		return err
	}
	for _, n := range notices {
		body, sig, err := SignFixture(n, key)
		if err != nil {
			return err
		}
		if err = s.SignedEvent(ctx, body, sig, key, FixtureState); err != nil {
			return err
		}
	}
	return nil
}
func (s Store) RunFixtureRecovery(ctx context.Context, key string) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_ = s.Recover(ctx, key)
		}
	}
}
