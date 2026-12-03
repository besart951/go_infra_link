package planning

import (
	"context"
	"encoding/json"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
	"time"
)

type HistoryEntry struct {
	ID       string          `json:"id"`
	Entity   string          `json:"entityId"`
	Kind     string          `json:"kind"`
	Action   string          `json:"action"`
	Revision int64           `json:"revision"`
	Before   json.RawMessage `json:"before"`
	After    json.RawMessage `json:"after"`
	Actor    string          `json:"actor"`
	At       time.Time       `json:"at"`
}

func (s Store) History(ctx context.Context, token, project string) ([]HistoryEntry, error) {
	var entries []HistoryEntry
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		entries, err = collect[HistoryEntry](ctx, tx, `SELECT 'p/'||h.entry_id,h.entity_id::text,h.kind,h.operation,h.revision,h.before_state,h.after_state,i.email,h.occurred_at
   FROM planning_history h JOIN identities i ON i.id=h.actor_id WHERE h.tenant_id=$1 AND h.project_id=$2
   UNION ALL SELECT 'e/'||e.cursor,e.row_id::text,e.row_after->>'kind',e.field,(e.row_after->>'revision')::bigint,to_jsonb(e.before_value),e.row_after,i.email,e.occurred_at
   FROM editor_changes e JOIN identities i ON i.id=e.actor_id WHERE e.tenant_id=$1 AND e.project_id=$2 AND (EXISTS(SELECT 1 FROM project_devices d
 WHERE d.tenant_id=e.tenant_id AND d.project_id=e.project_id AND d.device_id::text=coalesce(nullif(e.row_after->>'parentId',''),e.row_id::text))
 -- A deleted device keeps its journal in the project that held it.
 OR NOT EXISTS(SELECT 1 FROM editor_rows r WHERE r.tenant_id=e.tenant_id AND r.id::text=coalesce(nullif(e.row_after->>'parentId',''),e.row_id::text))) ORDER BY 9 DESC,1 DESC`, a.Tenant, project)
		return err
	})
	return entries, err
}

type Restoration struct {
	Entry     string `json:"entryId"`
	Revision  int64  `json:"expectedRevision"`
	Operation string `json:"operationId"`
}

func (s Store) Restore(ctx context.Context, token, project string, c Restoration) (Result, error) {
	var out Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}
		if err = lockStructure(ctx, tx, a.Tenant); err != nil {
			return err
		}
		out, err = idempotent(ctx, tx, a, c.Operation, c, func() (Result, error) {
			prefix, number, ok := strings.Cut(c.Entry, "/")
			n, err := strconv.ParseInt(number, 10, 64)
			if !ok || err != nil || n < 1 {
				return Result{}, access.ErrInput
			}
			if prefix == "e" {
				row, err := editor.RestoreTx(ctx, tx, token, project, n, c.Revision, c.Operation)
				return Result{row.Row.ID, row.Row.Revision}, err
			}
			if prefix != "p" {
				return Result{}, access.ErrInput
			}
			var node Node
			var kind string
			err = tx.QueryRow(ctx, "SELECT kind,after_state FROM planning_history WHERE tenant_id=$1 AND project_id=$2 AND entry_id=$3 AND after_state IS NOT NULL", a.Tenant, project, n).Scan(&kind, &node)
			if err != nil {
				return Result{}, notFound(err)
			}
			if kind != "facility" {
				return Result{}, access.ErrInput
			}
			restored, err := nodeChange(ctx, tx, token, a, Change{Action: "node.restore", ID: node.ID, Kind: node.Kind, Name: node.Name, Address: node.Address, Parent: node.Parent, Revision: c.Revision, Details: node.Details, SystemType: node.SystemType})
			if err != nil {
				return restored, err
			}
			return restored, err
		})
		return err
	})
	return out, notFound(err)
}
