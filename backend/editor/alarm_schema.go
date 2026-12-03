package editor

import (
	"context"
	"errors"

	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

type alarmSchema struct {
	revision int64
	parent   string
	metadata alarms.Metadata
}

func loadAlarmSchema(ctx context.Context, tx pgx.Tx, tenant string, b alarms.Binding) (alarmSchema, error) {
	var schema alarmSchema
	if !uuidText(b.SchemaID()) || b.AlarmTypeID != "" && !uuidText(b.AlarmTypeID) {
		return schema, Invalid{Field: "alarm"}
	}
	kind := "alarm_definition"
	if b.DefinitionID == "" {
		kind = "alarm_type"
	}
	err := tx.QueryRow(ctx, `SELECT revision,coalesce(parent_id::text,''),metadata FROM planning_catalog
 WHERE tenant_id=$1 AND id::text=$2 AND kind=$3 FOR SHARE`, tenant, b.SchemaID(), kind).Scan(&schema.revision, &schema.parent, &schema.metadata)
	if errors.Is(err, pgx.ErrNoRows) {
		return schema, Invalid{Field: "alarm"}
	}
	if err != nil {
		return schema, err
	}
	if b.DefinitionID != "" && b.AlarmTypeID != "" && b.AlarmTypeID != schema.metadata.AlarmType {
		return schema, Invalid{Field: "alarm"}
	}
	return schema, nil
}
