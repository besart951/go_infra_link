package planning

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

func resolveCatalogSchema(ctx context.Context, tx pgx.Tx, tenant string, old Entry, kind string, m *alarms.Metadata) error {
	switch kind {
	case "alarm_type":
		previous := map[string]alarms.Field{}
		for _, f := range old.Metadata.Fields {
			previous[f.ID] = f
		}
		keys := map[string]bool{}
		for index := range m.Fields {
			f := &m.Fields[index]
			record := previous[f.ID]
			if f.MappingID != "" && f.MappingID != record.MappingID {
				return invalidStructure("fields")
			}
			f.MappingID = record.MappingID
			if f.MappingID == "" {
				if err := tx.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&f.MappingID); err != nil {
					return err
				}
			}
			f.Key = strings.TrimSpace(f.Key)
			f.Group = strings.TrimSpace(f.Group)
			if !catalogText(f.Key, 100) || keys[f.Key] || utf8.RuneCountInString(f.Group) > 100 {
				return invalidStructure("fields")
			}
			keys[f.Key] = true
		}
	case "alarm_definition":
		if !m.Inherit {
			if len(m.Overrides) > 0 || m.TypeRevision != 0 {
				return invalidStructure("overrides")
			}
			return nil
		}
		var typ alarms.Metadata
		var revision int64
		err := tx.QueryRow(ctx, "SELECT metadata,revision FROM planning_catalog WHERE tenant_id=$1 AND kind='alarm_type' AND id::text=$2 FOR SHARE", tenant, m.AlarmType).Scan(&typ, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidStructure("alarmTypeId")
		}
		if err != nil {
			return err
		}
		if m.TypeRevision != revision {
			return ErrConflict
		}
		fields, err := alarms.Resolve(typ.Fields, m.Overrides)
		if err != nil {
			return invalidStructure("overrides")
		}
		m.Fields = fields
	}
	return nil
}

// Publish all effective definition schemas in the same transaction as the type edit.
func refreshDefinitions(ctx context.Context, tx pgx.Tx, a access.Actor, typ Result, meta alarms.Metadata) error {
	entries, err := collect[Entry](ctx, tx, "SELECT "+catFields+" FROM planning_catalog WHERE tenant_id=$1 AND kind='alarm_definition' AND metadata->>'alarmTypeId'=$2 AND metadata->>'useTypeFields'='true' ORDER BY id FOR UPDATE", a.Tenant, typ.ID)
	if err != nil {
		return err
	}
	for _, old := range entries {
		next := old
		next.Metadata.TypeRevision = typ.Revision
		fields, err := alarms.Resolve(meta.Fields, old.Metadata.Overrides)
		if err != nil {
			return InUse{1}
		}
		next.Metadata.Fields = fields
		if err = validateMappedFields(ctx, tx, a.Tenant, fields); err != nil {
			return err
		}
		if err = protectStoredAlarms(ctx, tx, a.Tenant, old, old.Parent, next.Metadata); err != nil {
			return err
		}
		if changesStoredMeaning(old, old.Parent, next.Metadata) {
			var used int
			if err = tx.QueryRow(ctx, catalogUsage, a.Tenant, old.ID).Scan(&used); err != nil {
				return err
			}
			if used > 0 {
				return InUse{used}
			}
		}
		if err = tx.QueryRow(ctx, "UPDATE planning_catalog SET metadata=$3,revision=revision+1 WHERE tenant_id=$1 AND id=$2 RETURNING revision", a.Tenant, old.ID, next.Metadata).Scan(&next.Revision); err != nil {
			return err
		}
		if err = history(ctx, tx, a, old.ID, "catalog", "catalog.update", next.Revision, old, next); err != nil {
			return err
		}
	}
	return nil
}

// Field and unit labels are part of the displayed schema. Refresh the version of every affected consumer.
func refreshSchemaUsers(ctx context.Context, tx pgx.Tx, a access.Actor, id string) error {
	entries, err := collect[Entry](ctx, tx, "SELECT "+catFields+` FROM planning_catalog AS consumer
  WHERE tenant_id=$1 AND kind IN ('alarm_type','alarm_definition')
    AND (parent_id::text=$2 OR EXISTS (SELECT 1 FROM jsonb_array_elements(metadata->'fields') f
      WHERE f->>'fieldId'=$2 OR f->>'unitId'=$2))
    AND (kind='alarm_type' OR metadata->>'useTypeFields' IS DISTINCT FROM 'true' OR NOT EXISTS (
      SELECT 1 FROM planning_catalog typ WHERE typ.tenant_id=consumer.tenant_id AND typ.kind='alarm_type'
        AND typ.id::text=consumer.metadata->>'alarmTypeId'
        AND (typ.parent_id::text=$2 OR EXISTS (SELECT 1 FROM jsonb_array_elements(typ.metadata->'fields') f
          WHERE f->>'fieldId'=$2 OR f->>'unitId'=$2))))
  ORDER BY id FOR UPDATE`, a.Tenant, id)
	if err != nil {
		return err
	}
	for _, old := range entries {
		next := old
		if err = tx.QueryRow(ctx, "UPDATE planning_catalog SET revision=revision+1 WHERE tenant_id=$1 AND id=$2 RETURNING revision", a.Tenant, old.ID).Scan(&next.Revision); err != nil {
			return err
		}
		if err = history(ctx, tx, a, next.ID, "catalog", "catalog.update", next.Revision, old, next); err != nil {
			return err
		}
		if next.Kind == "alarm_type" {
			if err = refreshDefinitions(ctx, tx, a, Result{next.ID, next.Revision}, next.Metadata); err != nil {
				return err
			}
		}
	}
	return nil
}
