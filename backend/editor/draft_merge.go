package editor

import (
	"context"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

// expectedBatchRevision checks a rehydrated delta without returning past
// server values to the browser. The caller holds the tenant equipment lock.
func expectedBatchRevision(ctx context.Context, tx pgx.Tx, a access.Actor, draft RowDraft) (int64, error) {
	if !draft.Reconcile {
		return draft.ExpectedRevision, nil
	}
	storage, err := StorageProject(ctx, tx, a.Tenant, a.Project, draft.ID)
	if err != nil {
		return 0, err
	}
	var current Row
	err = tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id=$3 FOR UPDATE",
		a.Tenant, storage, draft.ID).Scan(&current.ID, &current.Kind, &current.ParentID, &current.Revision, &current.Values)
	if err != nil {
		return 0, err
	}
	if current.Revision == draft.ExpectedRevision {
		return current.Revision, nil
	}
	if current.Revision < draft.ExpectedRevision {
		return 0, Conflict{current}
	}

	fields := make([]string, 0, len(draft.Values))
	for field, value := range draft.Values {
		if current.Values[field] != value {
			fields = append(fields, field)
		}
	}
	var covered int64
	var overlap bool
	// Shared equipment always uses the physical row revision. Accepted edits
	// can be journaled through any project that had access to that row.
	err = tx.QueryRow(ctx, `SELECT count(DISTINCT expected_revision),
        coalesce(bool_or(field LIKE '@%' OR field=ANY($5::text[])), false)
        FROM editor_changes
        WHERE tenant_id=$1 AND row_id=$2 AND expected_revision >= $3 AND expected_revision < $4
          AND row_after->'revision'=to_jsonb(expected_revision+1)`,
		a.Tenant, draft.ID, draft.ExpectedRevision, current.Revision, fields).Scan(&covered, &overlap)
	if err != nil {
		return 0, err
	}
	if overlap || covered != current.Revision-draft.ExpectedRevision {
		return 0, Conflict{current}
	}
	return current.Revision, nil
}
