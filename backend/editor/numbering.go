package editor

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func numberingField(field string) bool {
	return field == "number" || field == "systemPartId" || field == "apparatId"
}

// ValidateApparatNumber checks the canonical device placement. Its callers hold
// LockEquipment until commit, including when changing the system assignment.
func ValidateApparatNumber(ctx context.Context, tx pgx.Tx, tenant, device string) error {
	var system, part, apparatus, number string
	err := tx.QueryRow(ctx, `SELECT coalesce(a.system_id::text,''),coalesce(r.fields->>'systemPartId',''),
        coalesce(r.fields->>'apparatId',''),coalesce(r.fields->>'number','')
        FROM editor_rows r LEFT JOIN device_assignments a
          ON (a.tenant_id,a.project_id,a.device_id)=(r.tenant_id,r.project_id,r.id)
        WHERE r.tenant_id=$1 AND r.id=$2 AND r.kind='device'`, tenant, device).Scan(&system, &part, &apparatus, &number)
	if err != nil {
		return err
	}
	if system == "" || number == "" {
		return nil
	}
	normalized := strings.TrimLeft(number, "0")
	n, err := strconv.Atoi(normalized)
	if err != nil || strconv.Itoa(n) != normalized || n < 1 || n > 99 {
		return Invalid{Field: "number", Reason: "range"}
	}
	if !uuidText(part) {
		return Invalid{Field: "systemPartId"}
	}
	if !uuidText(apparatus) {
		return Invalid{Field: "apparatId"}
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(
        SELECT 1 FROM planning_catalog p JOIN planning_catalog d ON d.tenant_id=p.tenant_id
         AND d.id=$3 AND d.kind='device_type' AND (d.parent_id IS NULL OR d.parent_id=p.id)
        WHERE p.tenant_id=$1 AND p.id=$2 AND p.kind='system_part')`, tenant, part, apparatus).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return Invalid{Field: "apparatId", Reason: "reference"}
	}
	var duplicate bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(
        SELECT 1 FROM device_assignments a JOIN editor_rows r
            ON (r.tenant_id,r.project_id,r.id)=(a.tenant_id,a.project_id,a.device_id)
        WHERE a.tenant_id=$1 AND a.system_id=$2 AND a.device_id<>$3
            AND r.kind='device' AND r.fields->>'systemPartId'=$4 AND r.fields->>'apparatId'=$5
            AND ltrim(r.fields->>'number','0')=$6)`, tenant, system, device, part, apparatus, normalized).Scan(&duplicate)
	if err != nil {
		return err
	}
	if duplicate {
		return Invalid{Field: "number", Reason: "duplicate"}
	}
	return nil
}
