package planning

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

func catalogText(v string, n int) bool {
	return v != "" && strings.TrimSpace(v) == v && utf8.RuneCountInString(v) <= n && !strings.ContainsFunc(v, unicode.IsControl)
}
func catalogMetadata(ctx context.Context, tx pgx.Tx, tenant, kind string, m alarms.Metadata) error {
	allowed := map[string]string{
		"state_text": "referenceNumber values", "notification_class": "number eventCategory internalDescription meaning normNotNormal normError normNormal",
		"unit": "symbol", "alarm_field": "type defaultUnitId", "alarm_type": "fields", "alarm_definition": "alarmTypeId fields useTypeFields typeRevision overrides",
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err = json.Unmarshal(raw, &keys); err != nil {
		return err
	}
	whitelist := " " + allowed[kind] + " "
	for key := range keys {
		if !strings.Contains(whitelist, " "+key+" ") {
			return invalidStructure(key)
		}
	}
	switch kind {
	case "state_text":
		if m.Reference == nil || *m.Reference < 0 || *m.Reference > 4294967295 {
			return invalidStructure("referenceNumber")
		}
		seen := map[int]bool{}
		for i, v := range m.Values {
			if v.Position < 1 || v.Position > 16 || seen[v.Position] || utf8.RuneCountInString(v.Text) > 250 || strings.ContainsFunc(v.Text, unicode.IsControl) {
				return invalidStructure("values." + strconv.Itoa(i))
			}
			seen[v.Position] = true
		}
	case "notification_class":
		if m.Number == nil || *m.Number < 0 || *m.Number > 4194303 {
			return invalidStructure("number")
		}
		for _, s := range []struct{ k, v string }{{"eventCategory", m.Category}, {"internalDescription", m.Description}, {"meaning", m.Meaning}} {
			if !catalogText(s.v, 250) {
				return invalidStructure(s.k)
			}
		}
		for _, n := range []struct {
			k string
			v *int
		}{{"normNotNormal", m.Abnormal}, {"normError", m.Fault}, {"normNormal", m.Normal}} {
			if n.v == nil || *n.v < 0 || *n.v > 255 {
				return invalidStructure(n.k)
			}
		}
	case "unit":
		if !catalogText(m.Symbol, 20) {
			return invalidStructure("symbol")
		}
	case "alarm_field":
		if err := checkCatalogReference(ctx, tx, tenant, m.DefaultUnit, "unit", "defaultUnitId"); err != nil {
			return err
		}
		if !alarms.KnownType(m.Type) {
			return invalidStructure("type")
		}
	case "alarm_definition":
		if m.AlarmType == "" {
			return invalidStructure("alarmTypeId")
		}
		if err := checkCatalogReference(ctx, tx, tenant, m.AlarmType, "alarm_type", "alarmTypeId"); err != nil {
			return err
		}
		return validateMappedFields(ctx, tx, tenant, m.Fields)
	case "alarm_type":
		return validateMappedFields(ctx, tx, tenant, m.Fields)
	}
	return nil
}

func checkCatalogReference(ctx context.Context, tx pgx.Tx, tenant, id, kind, field string) error {
	err := catalogKind(ctx, tx, tenant, id, kind)
	if errors.Is(err, access.ErrDenied) || errors.Is(err, access.ErrInput) {
		return invalidStructure(field)
	}
	return err
}

// Existing BACnet bindings and immutable template versions retain values by field ID.
// A schema edit may add fields or change defaults without reinterpreting stored units.
func changesStoredMeaning(old Entry, parent string, next alarms.Metadata) bool {
	if old.ID == "" {
		return false
	}
	switch old.Kind {
	case "unit":
		return old.Metadata.Symbol != "" && old.Metadata.Symbol != next.Symbol
	case "alarm_field":
		typ := old.Metadata.Type
		if typ == "" {
			typ = "string"
		}
		return next.Type != "" && typ != next.Type
	case "alarm_definition":
		if old.Metadata.AlarmType != "" && old.Metadata.AlarmType != next.AlarmType {
			return true
		}
		units := map[string]string{}
		for _, f := range next.EffectiveFields(parent) {
			units[f.ID] = f.Unit
		}
		for _, f := range old.Metadata.EffectiveFields(old.Parent) {
			u, exists := units[f.ID]
			if !exists || u != f.Unit {
				return true
			}
		}
	}
	return false
}

const catalogUsage = `SELECT
 (SELECT count(*) FROM facility_nodes WHERE tenant_id=$1 AND system_type_id=$2) +
 (SELECT count(*) FROM device_assignments WHERE tenant_id=$1 AND (type_id=$2 OR alarm_id=$2)) +
 (SELECT count(*) FROM planning_catalog WHERE tenant_id=$1 AND
   (parent_id=$2 OR notification_id=$2 OR metadata->>'alarmTypeId'=$2::uuid::text OR metadata->>'defaultUnitId'=$2::uuid::text OR EXISTS (
     SELECT 1 FROM jsonb_array_elements(metadata->'fields') f WHERE f->>'fieldId'=$2::uuid::text OR f->>'unitId'=$2::uuid::text))) +
 (SELECT count(*) FROM editor_rows WHERE tenant_id=$1 AND
   ($2::uuid::text IN (fields->>'systemPartId',fields->>'apparatId',fields->>'stateTextId',fields->>'notificationClassId')
    OR $2::uuid::text IN ((nullif(fields->>'alarm','')::jsonb)->>'definitionId',(nullif(fields->>'alarm','')::jsonb)->>'alarmTypeId') OR ((nullif(fields->>'alarm','')::jsonb)->'values') ? $2::uuid::text)) +
 (SELECT count(*) FROM template_versions WHERE tenant_id=$1 AND
   ($2::uuid::text IN (body->'assignment'->>'typeId',body->'assignment'->>'alarmId',body->'device'->>'systemPartId',body->'device'->>'apparatId') OR EXISTS(
    SELECT 1 FROM jsonb_array_elements(body->'children') c WHERE $2::uuid::text IN
    (c->>'stateTextId',c->>'notificationClassId',(nullif(c->>'alarm','')::jsonb)->>'definitionId',(nullif(c->>'alarm','')::jsonb)->>'alarmTypeId') OR ((nullif(c->>'alarm','')::jsonb)->'values') ? $2::uuid::text)))`

func validateMappedFields(ctx context.Context, tx pgx.Tx, tenant string, fields []alarms.Field) error {
	seen := map[string]bool{}
	for i, f := range fields {
		key := "fields." + strconv.Itoa(i)
		if f.ID == "" || seen[f.ID] {
			return invalidStructure(key + ".fieldId")
		}
		seen[f.ID] = true
		var kind string
		err := tx.QueryRow(ctx, "SELECT coalesce(metadata->>'type','string') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='alarm_field'", tenant, f.ID).Scan(&kind)
		if err == pgx.ErrNoRows {
			return invalidStructure(key + ".fieldId")
		}
		if err != nil {
			return err
		}
		rules, err := alarms.ParseRules(kind, f.Validation)
		if err != nil {
			return invalidStructure(key + ".validation")
		}
		if !rules.Accepts(kind, f.Default) {
			return invalidStructure(key + ".defaultValue")
		}
		if err = checkCatalogReference(ctx, tx, tenant, f.Unit, "unit", key+".unitId"); err != nil {
			return err
		}
	}
	return nil
}
