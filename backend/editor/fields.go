package editor

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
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
		return Invalid{Field: field}
	}
	if field == "systemPartId" && value != row.Values[field] && row.Values["apparatId"] != "" {
		var parent string
		err := tx.QueryRow(ctx, "SELECT coalesce(parent_id::text,'') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='device_type' FOR SHARE",
			a.Tenant, row.Values["apparatId"]).Scan(&parent)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if parent != "" && parent != value {
			return Invalid{Field: "apparatId"}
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
			return Invalid{Field: field}
		}
		if err != nil {
			return err
		}
		if field == "apparatId" && parent != "" && parent != row.Values["systemPartId"] {
			return Invalid{Field: field}
		}
	}
	if field == "softwareReferenceId" {
		if value == row.ID {
			return Invalid{Field: field}
		}
		storage, err := StorageProject(ctx, tx, a.Tenant, a.Project, row.ParentID)
		if err != nil {
			return err
		}
		var id string
		err = tx.QueryRow(ctx, "SELECT id::text FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND parent_id::text=$4 AND kind='bacnet' FOR SHARE",
			a.Tenant, storage, value, row.ParentID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invalid{Field: field}
		}
		if err != nil {
			return err
		}
	}
	if field == "alarm" {
		_, err := prepareAlarm(ctx, tx, a.Tenant, value, "", copiedAlarm)
		return err
	}
	return nil
}

// ValidValues checks stored template values field by field. Catalogue and
// object references are resolved when a device is created from the template.
func ValidValues(kind string, values map[string]string) error {
	for field, value := range values {
		if !valid(kind, field, value) {
			return Invalid{Field: field}
		}
	}
	return nil
}
