package editor

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

var canonicalUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func uuidText(s string) bool { return canonicalUUID.MatchString(s) }

var deviceFields = map[string]int{
	"bmk": 10, "description": 250, "individualText": 250,
	"supplier": 250, "brand": 250, "model": 250, "motorValve": 250, "installationLocation": 250,
}

var catalogueFields = map[string]string{
	"systemPartId": "system_part", "apparatId": "device_type",
	"stateTextId": "state_text", "notificationClassId": "notification_class",
}

func textField(value string, min, max int) bool {
	length := utf8.RuneCountInString(value)
	return length >= min && length <= max && strings.TrimSpace(value) == value &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func integerField(value string, min, max int) bool {
	number, err := strconv.Atoi(value)
	return err == nil && number >= min && number <= max && strconv.Itoa(number) == value
}

func valid(kind, field, value string) bool {
	if kind == "device" {
		switch field {
		case "designation", "name":
			return textField(value, 1, 160)
		case "number":
			return value == "" || integerField(value, 1, 99)
		case "size", "rotation":
			return value == "" || integerField(value, 0, math.MaxInt32)
		case "phases":
			return value == "" || integerField(value, 1, 3)
		case "amperage", "power":
			if value == "" {
				return true
			}
			number, err := strconv.ParseFloat(value, 64)
			return err == nil && strings.TrimSpace(value) == value && number >= 0 && !math.IsInf(number, 0)
		case "acdc":
			return value == "" || value == "AC" || value == "DC"
		case "systemPartId", "apparatId":
			return value == "" || uuidText(value)
		default:
			max, ok := deviceFields[field]
			return ok && textField(value, 0, max)
		}
	}
	if kind != "bacnet" {
		return false
	}
	switch field {
	case "fixedText":
		return textField(value, 1, 250)
	case "description", "individualText":
		return textField(value, 0, 250)
	case "softwareType":
		switch value {
		case "AI", "AO", "AV", "BI", "BO", "BV", "MI", "MO", "MV", "CA", "EE", "LP", "NC", "SC", "TL":
			return true
		}
	case "softwareNumber":
		return integerField(value, 0, 65535)
	case "hardwareType":
		switch value {
		case "", "DO", "AO", "DI", "AI":
			return true
		}
	case "hardwareQuantity":
		return integerField(value, 0, 255)
	case "gmsVisible", "optional":
		return value == "true" || value == "false"
	case "softwareReferenceId", "stateTextId", "notificationClassId":
		return value == "" || uuidText(value)
	case "alarm":
		return value == "" || len(value) <= 48<<10
	}
	return false
}

func validateField(ctx context.Context, tx pgx.Tx, a access.Actor, row Row, field, value string) error {
	if !valid(row.Kind, field, value) {
		return Invalid{field}
	}
	if field == "systemPartId" && value != row.Values[field] && row.Values["apparatId"] != "" {
		var parent string
		err := tx.QueryRow(ctx, "SELECT coalesce(parent_id::text,'') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='device_type' FOR SHARE",
			a.Tenant, row.Values["apparatId"]).Scan(&parent)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if parent != "" && parent != value {
			return Invalid{"apparatId"}
		}
	}
	if value == "" {
		return nil
	}
	if kind, catalog := catalogueFields[field]; catalog {
		var parent string
		err := tx.QueryRow(ctx, "SELECT coalesce(parent_id::text,'') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind=$3 FOR SHARE",
			a.Tenant, value, kind).Scan(&parent)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invalid{field}
		}
		if err != nil {
			return err
		}
		if field == "apparatId" && parent != "" && parent != row.Values["systemPartId"] {
			return Invalid{field}
		}
	}
	if field == "softwareReferenceId" {
		if value == row.ID {
			return Invalid{field}
		}
		storage, err := StorageProject(ctx, tx, a.Tenant, a.Project, row.ParentID)
		if err != nil {
			return err
		}
		var id string
		err = tx.QueryRow(ctx, "SELECT id::text FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND parent_id::text=$4 AND kind='bacnet' FOR SHARE",
			a.Tenant, storage, value, row.ParentID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invalid{field}
		}
		if err != nil {
			return err
		}
	}
	if field == "alarm" {
		var binding alarms.Binding
		if err := json.Unmarshal([]byte(value), &binding); err != nil || !uuidText(binding.DefinitionID) {
			return Invalid{field}
		}
		var revision int64
		var parent string
		var metadata alarms.Metadata
		err := tx.QueryRow(ctx, "SELECT revision,coalesce(parent_id::text,''),metadata FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='alarm_definition' FOR SHARE", a.Tenant, binding.DefinitionID).Scan(&revision, &parent, &metadata)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invalid{field}
		}
		if err != nil {
			return err
		}
		if revision != binding.Revision {
			return Invalid{field}
		}
		fields := metadata.EffectiveFields(parent)
		if len(binding.Values) > len(fields) {
			return Invalid{field}
		}
		ids := make([]string, 0, len(fields))
		for _, field := range fields {
			ids = append(ids, field.ID)
		}
		rows, err := tx.Query(ctx, "SELECT id::text,coalesce(metadata->>'type','string') FROM planning_catalog WHERE tenant_id=$1 AND kind='alarm_field' AND id::text=ANY($2) FOR SHARE", a.Tenant, ids)
		if err != nil {
			return err
		}
		expected := make(map[string]string, len(fields))
		var id, kind string
		_, err = pgx.ForEachRow(rows, []any{&id, &kind}, func() error { expected[id] = kind; return nil })
		if err != nil {
			return err
		}
		for _, f := range fields {
			k, ok := expected[f.ID]
			v := binding.Values[f.ID]
			if !ok || (f.Required && v == "") || !alarms.ValueOK(k, v) {
				return Invalid{field}
			}
		}
		for key := range binding.Values {
			if _, ok := expected[key]; !ok {
				return Invalid{field}
			}
		}
	}
	return nil
}
