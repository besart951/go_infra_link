package editor

import (
	"context"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

// LockEquipment orders geometry, sharing and row writes before locking individual
// project cursors. Writers in two projects can refer to the same underlying row.
func LockEquipment(ctx context.Context, tx pgx.Tx, tenant string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,3342))", tenant)
	return err
}

func StorageProject(ctx context.Context, tx pgx.Tx, tenant, project, rowID string) (string, error) {
	var storage string
	err := tx.QueryRow(ctx, "SELECT storage_project_id FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3", tenant, project, rowID).Scan(&storage)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", access.ErrDenied
	}
	return storage, err
}

// A cursor gap asks a peer to take a new authorized snapshot. This avoids
// copying a private source-project operation, actor or history into its journal.
func InvalidatePeers(ctx context.Context, tx pgx.Tx, tenant, project, deviceID string) error {
	_, err := tx.Exec(ctx, `SELECT invalidate_editor_stream(s.tenant_id,s.project_id) FROM project_streams s WHERE tenant_id=$1 AND project_id<>$2 AND
 EXISTS(SELECT 1 FROM project_devices d WHERE (d.tenant_id,d.project_id)=(s.tenant_id,s.project_id) AND d.device_id::text=$3)`, tenant, project, deviceID)
	return err
}

// deliverChange rechecks the device link after polling and holds its read lock
// across the bounded write. A detached device can only cause a snapshot reset.
func (s Store) deliverChange(ctx context.Context, token, project string, c Change, write func() error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,3342))", a.Tenant); err != nil {
			return err
		}
		device := c.Row.ParentID
		if device == "" {
			device = c.Row.ID
		}
		var visible bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_devices WHERE tenant_id=$1 AND project_id=$2 AND device_id::text=$3)", a.Tenant, project, device).Scan(&visible); err != nil {
			return err
		}
		if !visible {
			return errDetached
		}
		return write()
	})
}

var errDetached = errors.New("device_detached")
