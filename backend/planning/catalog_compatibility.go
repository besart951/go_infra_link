package planning

import (
	"context"
	"reflect"

	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

type publishedRule struct {
	field alarms.Field
	kind  string
	rules alarms.Rules
}

// Captures retain the original binding. Test every version and every current object
// against the prospective definition while the definition row is locked for update.
func protectStoredAlarms(ctx context.Context, tx pgx.Tx, tenant string, old Entry, parent string, next alarms.Metadata) error {
	fields := next.EffectiveFields(parent)
	if (old.Kind != "alarm_definition" && old.Kind != "alarm_type") || reflect.DeepEqual(old.Metadata.EffectiveFields(old.Parent), fields) {
		return nil
	}
	// A saved typed binding cannot silently change a field's physical unit or lose a stored value.
	nextUnits := make(map[string]string, len(fields))
	for _, f := range fields {
		nextUnits[f.ID] = f.Unit
	}
	changedMeaning := false
	for _, f := range old.Metadata.EffectiveFields(old.Parent) {
		unit, ok := nextUnits[f.ID]
		if !ok || f.Unit != unit {
			changedMeaning = true
			break
		}
	}
	ids := make([]string, 0, len(fields))
	for _, f := range fields {
		ids = append(ids, f.ID)
	}
	kinds := map[string]string{}
	rows, err := tx.Query(ctx, `SELECT id::text,coalesce(metadata->>'type','string') FROM planning_catalog WHERE tenant_id=$1 AND kind='alarm_field' AND id::text=ANY($2)`, tenant, ids)
	if err != nil {
		return err
	}
	var fieldID, kind string
	if _, err = pgx.ForEachRow(rows, []any{&fieldID, &kind}, func() error { kinds[fieldID] = kind; return nil }); err != nil {
		return err
	}
	checks := make([]publishedRule, 0, len(fields))
	for _, f := range fields {
		kind := kinds[f.ID]
		if kind == "" {
			return invalidStructure("fields")
		}
		r, err := alarms.ParseRules(kind, f.Validation)
		if err != nil {
			return invalidStructure("fields")
		}
		checks = append(checks, publishedRule{f, kind, r})
	}
	rows, err = tx.Query(ctx, `SELECT binding FROM (
   SELECT NULLIF(fields->>'alarm','')::jsonb AS binding FROM editor_rows WHERE tenant_id=$1 AND kind='bacnet'
   UNION ALL
   SELECT NULLIF(child->>'alarm','')::jsonb FROM template_versions
   CROSS JOIN LATERAL jsonb_array_elements(body->'children') child WHERE tenant_id=$1
 ) stored WHERE coalesce(nullif(binding->>'definitionId',''),binding->>'alarmTypeId')=$2`, tenant, old.ID)
	if err != nil {
		return err
	}
	var binding alarms.Binding
	incompatible := 0
	_, err = pgx.ForEachRow(rows, []any{&binding}, func() error {
		if changedMeaning {
			incompatible++
			binding = alarms.Binding{}
			return nil
		}
		for _, c := range checks {
			value, present := binding.Values[c.field.ID]
			if !present || binding.Sources[c.field.ID] == "default" {
				value = c.field.Default
			}
			if c.field.Required && value == "" || c.field.Editable != nil && !*c.field.Editable && value != c.field.Default || !c.rules.Accepts(c.kind, value) {
				incompatible++
				break
			}
		}
		// The database driver unmarshals JSON into this destination for each row.
		binding = alarms.Binding{}
		return nil
	})
	if err != nil {
		return err
	}
	if incompatible > 0 {
		return InUse{incompatible}
	}
	return nil
}
