package planning

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

type storedObject struct {
	ID     string
	Fields map[string]string
}

func captureObjects(ctx context.Context, tx pgx.Tx, tenant, project, device string) ([]storedObject, error) {
	return collect[storedObject](ctx, tx, `SELECT id::text,fields FROM project_editor_rows
 WHERE tenant_id=$1 AND project_id=$2 AND parent_id=$3 ORDER BY id`, tenant, project, device)
}

// First allocate every object, then resolve its references. A forward link or
// a cycle thus points to the new device's own objects after copy/application.
func instantiateObjects(ctx context.Context, tx pgx.Tx, key []byte, tenant, project, device, operation string, ids []string, fields []map[string]string) error {
	if len(ids) != 0 && len(ids) != len(fields) {
		return access.ErrInput
	}
	fresh := make(map[string]string, len(ids))
	changes := make([]editor.Change, len(fields))
	for i, source := range fields {
		values := maps.Clone(source)
		delete(values, "softwareReferenceId")
		if values["alarm"] != "" {
			alarm, err := currentAlarmForCopy(ctx, tx, tenant, values["alarm"])
			if err != nil {
				return err
			}
			values["alarm"] = alarm
		}
		change, err := editor.CreateTxHash(ctx, tx, key, project, editor.NewRow{Kind: "bacnet", ParentID: device, Values: values, OperationID: operation + ":child:" + strconv.Itoa(i)})
		if err != nil {
			return err
		}
		changes[i] = change
		if len(ids) > 0 {
			fresh[ids[i]] = change.Row.ID
		}
	}
	for i, source := range fields {
		ref := source["softwareReferenceId"]
		if ref == "" {
			continue
		}
		target := fresh[ref]
		if target == "" {
			return editor.Invalid{Field: "softwareReferenceId"}
		}
		row := changes[i].Row
		if _, err := editor.SaveTxHash(ctx, tx, key, project, editor.Edit{RowID: row.ID, Field: "softwareReferenceId", Value: target, ExpectedRevision: row.Revision, OperationID: operation + ":ref:" + strconv.Itoa(i)}); err != nil {
			return err
		}
	}
	return nil
}

// Refresh only trusted, already-persisted bindings. Editor requests still need the current revision.
func currentAlarmForCopy(ctx context.Context, tx pgx.Tx, tenant, raw string) (string, error) {
	var binding alarms.Binding
	if json.Unmarshal([]byte(raw), &binding) != nil {
		return "", editor.Invalid{Field: "alarm"}
	}
	var metadata alarms.Metadata
	var revision int64
	var parent string
	err := tx.QueryRow(ctx, "SELECT metadata,revision,coalesce(parent_id::text,'') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='alarm_definition' FOR SHARE", tenant, binding.DefinitionID).Scan(&metadata, &revision, &parent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", editor.Invalid{Field: "alarm"}
	}
	if err != nil {
		return "", err
	}
	if binding.Revision == revision {
		return raw, nil
	}
	if binding.Values == nil {
		binding.Values = map[string]string{}
	}
	for _, f := range metadata.EffectiveFields(parent) {
		if _, exists := binding.Values[f.ID]; !exists {
			binding.Values[f.ID] = f.Default
		}
	}
	binding.Revision = revision
	encoded, err := json.Marshal(binding)
	return string(encoded), err
}
