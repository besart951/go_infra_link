package planning

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func manager(ctx context.Context, tx pgx.Tx, a access.Actor) (bool, error) {
	var yes bool
	err := tx.QueryRow(ctx, "SELECT administer FROM memberships WHERE tenant_id=$1 AND person_id=$2", a.Tenant, a.Person).Scan(&yes)
	return yes, err
}
func catalogKind(ctx context.Context, tx pgx.Tx, tenant, id, want string) error {
	if id == "" {
		return nil
	}
	var kind string
	err := tx.QueryRow(ctx, "SELECT kind FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2", tenant, id).Scan(&kind)
	if err != nil {
		return notFound(err)
	}
	if kind != want {
		return access.ErrInput
	}
	return nil
}
func catalogChange(ctx context.Context, tx pgx.Tx, a access.Actor, c Change) (Result, error) {
	var out Result
	yes, err := manager(ctx, tx, a)
	if err != nil {
		return out, err
	}
	if !yes {
		return out, access.ErrDenied
	}
	var old Entry
	if c.Action != "catalog.create" {
		err = tx.QueryRow(ctx, "SELECT "+catFields+" FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 FOR UPDATE", a.Tenant, c.ID).Scan(&old.ID, &old.Kind, &old.Name, &old.Parent, &old.Notification, &old.Revision, &old.Code, &old.NumberMin, &old.NumberMax, &old.Metadata)
		if err != nil {
			return out, notFound(err)
		}
		if old.Revision != c.Revision {
			return out, ErrConflict
		}
		c.Kind = old.Kind
	}
	if c.Action == "catalog.delete" {
		var count int
		err = tx.QueryRow(ctx, catalogUsage, a.Tenant, c.ID).Scan(&count)
		if err != nil {
			return out, err
		}
		if count > 0 {
			return out, InUse{count}
		}
		if _, err = tx.Exec(ctx, "DELETE FROM planning_catalog WHERE tenant_id=$1 AND id=$2", a.Tenant, c.ID); err != nil {
			return out, err
		}
		out = Result{c.ID, old.Revision + 1}
		return out, history(ctx, tx, a, c.ID, "catalog", c.Action, out.Revision, old, nil)
	}
	if !textOK(c.Name) {
		return out, access.ErrInput
	}
	// Names are unique per kind regardless of case ("Pumpe" and "pumpe" are the same entry).
	var sameName bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM planning_catalog WHERE tenant_id=$1 AND kind=$2 AND lower(name)=lower($3) AND id::text<>$4)", a.Tenant, c.Kind, c.Name, old.ID).Scan(&sameName); err != nil {
		return out, err
	}
	if sameName {
		return out, invalidBecause("name", "duplicate")
	}
	coded := c.Kind == "system_type" || c.Kind == "system_part" || c.Kind == "device_type"
	if (!coded && c.Code != "") || (c.Kind != "system_type" && (c.NumberMin != 0 || c.NumberMax != 0)) {
		return out, invalidStructure("code")
	}
	metadata := old.Metadata
	if c.Metadata != nil {
		metadata = *c.Metadata
		if err := normalizeValidationJSON(&metadata); err != nil {
			return out, err
		}
		if err := resolveCatalogSchema(ctx, tx, a.Tenant, old, c.Kind, &metadata); err != nil {
			return out, err
		}
		if err := catalogMetadata(ctx, tx, a.Tenant, c.Kind, metadata); err != nil {
			return out, err
		}
		if c.Kind == "alarm_definition" && c.Parent != "" {
			return out, invalidStructure("fields")
		}
	} else if old.ID == "" {
		switch c.Kind {
		case "unit":
			return out, invalidStructure("symbol")
		case "state_text":
			return out, invalidStructure("referenceNumber")
		}
	}
	if err = protectStoredAlarms(ctx, tx, a.Tenant, old, c.Parent, metadata); err != nil {
		return out, err
	}
	if changesStoredMeaning(old, c.Parent, metadata) {
		var count int
		if err := tx.QueryRow(ctx, catalogUsage, a.Tenant, c.ID).Scan(&count); err != nil {
			return out, err
		}
		if count > 0 {
			return out, InUse{count}
		}
	}
	switch c.Kind {
	case "system_type":
		if c.Parent != "" || c.Notification != "" {
			return out, access.ErrInput
		}
		c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
		if !typeCode.MatchString(c.Code) {
			return out, invalidStructure("code")
		}
		if c.NumberMin < 1 || c.NumberMin > math.MaxInt32 {
			return out, invalidStructure("numberMin")
		}
		if c.NumberMax < c.NumberMin || c.NumberMax > math.MaxInt32 {
			return out, invalidStructure("numberMax")
		}
		var used bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM planning_catalog WHERE tenant_id=$1 AND kind='system_type' AND code=$2 AND id::text<>$3)", a.Tenant, c.Code, old.ID).Scan(&used)
		if err != nil {
			return out, err
		}
		if used {
			return out, invalidBecause("code", "duplicate")
		}
		// Number ranges of system types must not overlap, or numbers become ambiguous.
		var overlap bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM planning_catalog WHERE tenant_id=$1 AND kind='system_type' AND id::text<>$2 AND number_min<=$4 AND number_max>=$3)", a.Tenant, old.ID, c.NumberMin, c.NumberMax).Scan(&overlap)
		if err != nil {
			return out, err
		}
		if overlap {
			return out, invalidBecause("numberMin", "overlap")
		}
		if old.ID != "" {
			err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM facility_nodes WHERE tenant_id=$1 AND system_type_id=$2 AND (details->>'number')::int NOT BETWEEN $3 AND $4)", a.Tenant, old.ID, c.NumberMin, c.NumberMax).Scan(&used)
			if err != nil {
				return out, err
			}
			if used {
				return out, invalidBecause("numberMax", "in_use")
			}
		}
	case "alarm_definition":
		if err = catalogKind(ctx, tx, a.Tenant, c.Parent, "alarm_field"); err != nil {
			return out, err
		}
		if err = catalogKind(ctx, tx, a.Tenant, c.Notification, "notification_class"); err != nil {
			return out, err
		}
	case "device_type":
		if err = catalogKind(ctx, tx, a.Tenant, c.Parent, "system_part"); err != nil {
			return out, err
		}
		if c.Notification != "" {
			return out, access.ErrInput
		}
		if old.ID != "" && c.Parent != "" && c.Parent != old.Parent {
			var incompatible int
			err = tx.QueryRow(ctx, `SELECT count(*) FROM device_assignments a JOIN editor_rows r
                ON (r.tenant_id,r.project_id,r.id)=(a.tenant_id,a.project_id,a.device_id)
                WHERE a.tenant_id=$1 AND a.system_id IS NOT NULL AND r.kind='device'
                    AND r.fields->>'apparatId'=$2 AND coalesce(r.fields->>'number','')<>''
                    AND coalesce(r.fields->>'systemPartId','')<>$3`, a.Tenant, old.ID, c.Parent).Scan(&incompatible)
			if err != nil {
				return out, err
			}
			if incompatible > 0 {
				return out, InUse{Count: incompatible}
			}
		}
	case "system_part", "alarm_field", "notification_class", "state_text", "unit", "alarm_type":
		if c.Parent != "" || c.Notification != "" {
			return out, access.ErrInput
		}
	default:
		return out, access.ErrInput
	}
	if c.Kind == "system_part" || c.Kind == "device_type" {
		if c.Code, err = designationCode(ctx, tx, a.Tenant, c, old); err != nil {
			return out, err
		}
		c.NumberMin, c.NumberMax = 0, 0
	}
	if old.ID == "" {
		err = tx.QueryRow(ctx, "INSERT INTO planning_catalog(tenant_id,kind,name,parent_id,notification_id,code,number_min,number_max,metadata) VALUES($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,$6,$7,$8,$9) RETURNING id::text,revision", a.Tenant, c.Kind, c.Name, c.Parent, c.Notification, c.Code, c.NumberMin, c.NumberMax, metadata).Scan(&out.ID, &out.Revision)
	} else {
		err = tx.QueryRow(ctx, "UPDATE planning_catalog SET name=$3,parent_id=NULLIF($4,'')::uuid,notification_id=NULLIF($5,'')::uuid,code=$6,number_min=$7,number_max=$8,metadata=$9,revision=revision+1 WHERE tenant_id=$1 AND id=$2 RETURNING id::text,revision", a.Tenant, c.ID, c.Name, c.Parent, c.Notification, c.Code, c.NumberMin, c.NumberMax, metadata).Scan(&out.ID, &out.Revision)
	}
	if err != nil {
		var duplicate *pgconn.PgError
		if errors.As(err, &duplicate) && duplicate.Code == "23505" {
			switch duplicate.ConstraintName {
			case "catalog_state_text_reference":
				return out, invalidStructure("referenceNumber")
			case "catalog_notification_number":
				return out, invalidStructure("number")
			}
		}
		return out, err
	}
	updated := Entry{out.ID, c.Kind, c.Name, c.Parent, c.Notification, out.Revision, c.Code, c.NumberMin, c.NumberMax, metadata}
	if c.Kind == "alarm_type" && old.ID != "" {
		if err := refreshDefinitions(ctx, tx, a, out, metadata); err != nil {
			return out, err
		}
	}
	if old.ID != "" && (c.Kind == "alarm_field" || c.Kind == "unit") {
		if err := refreshSchemaUsers(ctx, tx, a, old.ID); err != nil {
			return out, err
		}
	}
	var before any
	if old.ID != "" {
		before = old
	}
	return out, history(ctx, tx, a, out.ID, "catalog", c.Action, out.Revision, before, updated)
}

func assign(ctx context.Context, tx pgx.Tx, a access.Actor, c Change) (Result, error) {
	var out Result
	storage, err := editor.StorageProject(ctx, tx, a.Tenant, a.Project, c.ID)
	if err != nil {
		return out, err
	}
	var kind string
	if err := tx.QueryRow(ctx, "SELECT kind FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3", a.Tenant, storage, c.ID).Scan(&kind); err != nil {
		return out, notFound(err)
	}
	if kind != "device" {
		return out, access.ErrInput
	}
	if c.Parent != "" {
		n, err := getNode(ctx, tx, a, c.Parent)
		if err != nil {
			return out, err
		}
		if n.Kind != "system" {
			return out, access.ErrInput
		}
	}
	if err := catalogKind(ctx, tx, a.Tenant, c.Alarm, "alarm_definition"); err != nil {
		return out, err
	}
	if c.Revision < 0 {
		return out, access.ErrInput
	}
	// Keep a hidden source system private when editing a directly shared device.
	if storage != a.Project {
		var hidden bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM device_assignments d WHERE tenant_id=$1 AND device_id=$2 AND system_id IS NOT NULL AND
   NOT EXISTS(SELECT 1 FROM project_facilities f WHERE f.tenant_id=d.tenant_id AND f.project_id=$3 AND f.id=d.system_id))`, a.Tenant, c.ID, a.Project).Scan(&hidden); err != nil {
			return out, err
		}
		if hidden {
			return out, access.ErrDenied
		}
	}
	var visibleBefore []string
	if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT project_id::text FROM project_devices WHERE tenant_id=$1 AND device_id=$2)`,
		a.Tenant, c.ID).Scan(&visibleBefore); err != nil {
		return out, err
	}
	old, err := collect[Assignment](ctx, tx, "SELECT "+assignFields+" FROM project_device_assignments WHERE tenant_id=$1 AND project_id=$2 AND device_id=$3", a.Tenant, a.Project, c.ID)
	if err != nil {
		return out, err
	}
	if len(old) == 0 && c.Revision != 0 || len(old) > 0 && old[0].Revision != c.Revision {
		return out, ErrConflict
	}
	err = tx.QueryRow(ctx, `INSERT INTO device_assignments(tenant_id,project_id,device_id,system_id,alarm_id) VALUES($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid)
 ON CONFLICT(tenant_id,project_id,device_id) DO UPDATE SET system_id=excluded.system_id,alarm_id=excluded.alarm_id,revision=device_assignments.revision+1 RETURNING device_id::text,revision`, a.Tenant, storage, c.ID, c.Parent, c.Alarm).Scan(&out.ID, &out.Revision)
	if err != nil {
		return out, err
	}
	if c.Parent != "" && (len(old) == 0 || old[0].System != c.Parent) {
		if err := editor.ValidateApparatNumber(ctx, tx, a.Tenant, c.ID); err != nil {
			return out, err
		}
	}
	var before any
	if len(old) > 0 {
		before = old[0]
	}
	// Invalidate every affected project once, including tabs in the caller's
	// project when this change removes its only inherited path to the device.
	if _, err := tx.Exec(ctx, `SELECT invalidate_editor_stream(s.tenant_id,s.project_id) FROM project_streams s
        WHERE s.tenant_id=$1 AND (s.project_id::text=ANY($2::text[]) OR EXISTS(
            SELECT 1 FROM project_devices d WHERE (d.tenant_id,d.project_id)=(s.tenant_id,s.project_id) AND d.device_id=$3))`,
		a.Tenant, visibleBefore, c.ID); err != nil {
		return out, err
	}
	return out, history(ctx, tx, a, c.ID, "assignment", c.Action, out.Revision, before, Assignment{c.ID, c.Parent, c.Alarm, out.Revision})
}

var deviceCode = regexp.MustCompile("^[A-Z0-9]{1,8}$")

// designationCode returns the code a system part or apparat contributes to
// the device designation. A blank code keeps the stored one or is derived
// from the name with a numeric suffix until it is unique in the company.
func designationCode(ctx context.Context, tx pgx.Tx, tenant string, c Change, old Entry) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(c.Code))
	taken := func(candidate string) (bool, error) {
		var used bool
		err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM planning_catalog WHERE tenant_id=$1 AND kind=$2 AND code=$3 AND id::text<>$4)", tenant, c.Kind, candidate, old.ID).Scan(&used)
		return used, err
	}
	if code == "" && old.Code != "" {
		return old.Code, nil
	}
	if code != "" {
		if !deviceCode.MatchString(code) {
			return "", invalidStructure("code")
		}
		used, err := taken(code)
		if err != nil {
			return "", err
		}
		if used {
			return "", invalidStructure("code")
		}
		return code, nil
	}
	stem := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToUpper(c.Name))
	if len(stem) > 3 {
		stem = stem[:3]
	}
	if stem == "" {
		stem = "X"
	}
	for n := 1; n < 10000; n++ {
		candidate := stem
		if n > 1 {
			candidate += strconv.Itoa(n)
		}
		used, err := taken(candidate)
		if err != nil {
			return "", err
		}
		if !used {
			return candidate, nil
		}
	}
	return "", invalidStructure("code")
}
