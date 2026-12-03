package editor

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"strconv"
)

// RestoreTx adds a new revision containing the selected historical snapshot.
func RestoreTx(ctx context.Context, tx pgx.Tx, token, project string, entry, expected int64, operation string) (Change, error) {
	var out Change
	a, err := access.Scope(ctx, tx, token, project)
	if err != nil {
		return out, err
	}
	if !a.CanWrite {
		return out, access.ErrDenied
	}
	if err = LockEquipment(ctx, tx, a.Tenant); err != nil {
		return out, err
	}
	var cursor int64
	if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE", a.Tenant, project).Scan(&cursor); err != nil {
		return out, err
	}
	var desired Row
	err = tx.QueryRow(ctx, "SELECT row_after FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND cursor=$3", a.Tenant, project, entry).Scan(&desired)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, access.ErrDenied
	}
	if err != nil {
		return out, err
	}
	storage, err := StorageProject(ctx, tx, a.Tenant, project, desired.ID)
	if err != nil {
		return out, err
	}
	var current Row
	err = tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id=$3 FOR UPDATE", a.Tenant, storage, desired.ID).Scan(&current.ID, &current.Kind, &current.ParentID, &current.Revision, &current.Values)
	if err != nil {
		return out, err
	}
	if expected != current.Revision {
		return out, Conflict{current}
	}
	before, err := json.Marshal(current.Values)
	if err != nil {
		return out, err
	}
	for k, v := range desired.Values {
		if k == "number" && v == current.Values[k] {
			continue
		}
		if k == "alarm" && v != "" && desired.Kind == "bacnet" {
			currentSchema, err := RefreshTemplateAlarm(ctx, tx, a.Tenant, v)
			if err != nil {
				return out, err
			}
			binding, err := prepareAlarm(ctx, tx, a.Tenant, currentSchema, "", copiedAlarm)
			if err != nil {
				return out, err
			}
			desired.Values[k] = binding
			continue
		}
		if err = validateField(ctx, tx, a, desired, k, v); err != nil {
			return out, err
		}
	}
	desired.Revision = current.Revision + 1
	_, err = tx.Exec(ctx, "UPDATE editor_rows SET fields=$4,revision=$5 WHERE tenant_id=$1 AND project_id=$2 AND id=$3", a.Tenant, storage, desired.ID, desired.Values, desired.Revision)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		if desired.Kind == "bacnet" {
			return out, Invalid{Field: "softwareNumber", Reason: "duplicate"}
		}
		return out, Invalid{Field: "designation", Reason: "duplicate"}
	}
	if err != nil {
		return out, err
	}
	if desired.Kind == "device" &&
		(desired.Values["number"] != current.Values["number"] ||
			desired.Values["systemPartId"] != current.Values["systemPartId"] ||
			desired.Values["apparatId"] != current.Values["apparatId"]) {
		if err := ValidateApparatNumber(ctx, tx, a.Tenant, desired.ID); err != nil {
			return out, err
		}
	}
	out = Change{desired, cursor + 1}
	err = record(ctx, tx, a, out, Edit{RowID: desired.ID, Field: "@restore", Value: strconv.FormatInt(entry, 10), ExpectedRevision: expected, OperationID: operation}, string(before))
	return out, err
}
