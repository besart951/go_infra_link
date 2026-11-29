package editor

import (
	"context"
	"errors"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

const batchLimit = 64

type delivery struct {
	Changes         []Change
	Count           int
	CanWrite, Reset bool
}

// Each read is authorized from the database. Presence is a short lease and is
// counted per person, including only sessions which still see this project.
func (s Store) poll(ctx context.Context, token, project string, after int64, connection *string) (delivery, error) {
	var out delivery
	var nextConnection string
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		out.CanWrite = a.CanWrite
		var high int64
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, project).Scan(&high); err != nil {
			return err
		}
		if after < 0 || after > high || high-after > batchLimit {
			out.Reset = true
			return nil
		}
		rows, err := tx.Query(ctx, "SELECT row_after,cursor FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND cursor>$3 ORDER BY cursor LIMIT $4", a.Tenant, project, after, batchLimit)
		if err != nil {
			return err
		}
		out.Changes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change])
		if err != nil {
			return err
		}
		if int64(len(out.Changes)) != high-after {
			out.Reset = true
			return nil
		}
		if *connection == "" {
			if _, err = tx.Exec(ctx, "DELETE FROM editor_presence WHERE expires_at<now()"); err != nil {
				return err
			}
			err = tx.QueryRow(ctx, "INSERT INTO editor_presence(tenant_id,project_id,session_hash,expires_at,delivered_cursor) VALUES($1,$2,$3,now()+interval '15 seconds',$4) RETURNING connection_id::text", a.Tenant, project, access.Digest(token), after).Scan(&nextConnection)
		} else {
			_, err = tx.Exec(ctx, "UPDATE editor_presence SET expires_at=now()+interval '15 seconds',delivered_cursor=$2 WHERE connection_id=$1 AND (expires_at<now()+interval '8 seconds' OR delivered_cursor<$2)", *connection, after)
		}
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(DISTINCT s.person_id) FROM editor_presence e
   JOIN sessions s ON s.token_hash=e.session_hash AND s.tenant_id=e.tenant_id
   JOIN project_access a ON (a.tenant_id,a.project_id,a.person_id)=(e.tenant_id,e.project_id,s.person_id)
   WHERE e.tenant_id=$1 AND e.project_id=$2 AND e.expires_at>now() AND s.expires_at>now()`, a.Tenant, project).Scan(&out.Count)
	})
	if err == nil && nextConnection != "" {
		*connection = nextConnection
	}
	return out, err
}

func (s Store) leave(id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = s.Pool.Exec(ctx, "DELETE FROM editor_presence WHERE connection_id=$1", id)
}
func revoked(err error) bool {
	return errors.Is(err, access.ErrDenied) || errors.Is(err, access.ErrSession)
}
