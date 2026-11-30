package organization

import (
	"context"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

func policyChange(ctx context.Context, tx pgx.Tx, a actor, c Command) error {
	if c.Action != "role.archive" && c.Action != "phase.delete" && !validName(c.Name, 160) {
		return invalidField("name")
	}
	if c.Action == "phase.create" || c.Action == "phase.update" {
		var used bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM organization_phases WHERE tenant_id=$1 AND name=$2 AND ($3 OR id<>$4))", a.tenant, c.Name, c.Action == "phase.create", c.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return invalidField("name")
		}
	}
	switch c.Action {
	case "phase.create":
		_, err := tx.Exec(ctx, "INSERT INTO org_phases(tenant_id,name) VALUES($1,$2)", a.tenant, c.Name)
		return err
	case "phase.update", "phase.delete":
		var version int64
		err := tx.QueryRow(ctx, "SELECT version FROM organization_phases WHERE tenant_id=$1 AND id=$2", a.tenant, c.ID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) || version != c.Version && err == nil {
			return errConflict
		}
		if err != nil {
			return err
		}
		if c.Action == "phase.update" {
			return changed(tx.Exec(ctx, `INSERT INTO org_phases(tenant_id,id,name) VALUES($1,$2,$3)
    ON CONFLICT(tenant_id,id) DO UPDATE SET name=excluded.name,version=org_phases.version+1`, a.tenant, c.ID, c.Name))
		}
		var used bool
		if err = tx.QueryRow(ctx, `SELECT $2='planning' OR EXISTS(SELECT 1 FROM projects WHERE tenant_id=$1 AND phase=$2)
  OR EXISTS(SELECT 1 FROM phase_grants WHERE tenant_id=$1 AND phase=$2)`, a.tenant, c.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return errInUse
		}
		if _, err = tx.Exec(ctx, "DELETE FROM org_role_rights WHERE tenant_id=$1 AND phase_id=$2", a.tenant, c.ID); err != nil {
			return err
		}
		return changed(tx.Exec(ctx, "DELETE FROM org_phases WHERE tenant_id=$1 AND id=$2", a.tenant, c.ID))
	case "role.create", "role.update", "role.archive":
	default:
		return access.ErrInput
	}
	id := c.ID
	if c.Action == "role.create" {
		if err := tx.QueryRow(ctx, "INSERT INTO org_roles(tenant_id,name) VALUES($1,$2) RETURNING id", a.tenant, c.Name).Scan(&id); err != nil {
			return err
		}
	} else {
		// Project authorization holds shared project-row locks until its data frame or
		// write completes. Touch affected projects to fence current and snapshot readers.
		if _, err := tx.Exec(ctx, `UPDATE projects p SET phase=p.phase WHERE tenant_id=$1 AND EXISTS(SELECT 1 FROM project_role_assignments ar WHERE ar.tenant_id=p.tenant_id AND ar.project_id=p.id AND ar.role_id::text=$2)`, a.tenant, id); err != nil {
			return err
		}
		if c.Action == "role.archive" {
			return changed(tx.Exec(ctx, "UPDATE org_roles SET archived=true,version=version+1 WHERE tenant_id=$1 AND id::text=$2 AND version=$3 AND NOT archived", a.tenant, id, c.Version))
		}
		if err := changed(tx.Exec(ctx, "UPDATE org_roles SET name=$4,version=version+1 WHERE tenant_id=$1 AND id::text=$2 AND version=$3 AND NOT archived", a.tenant, id, c.Version, c.Name)); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "DELETE FROM org_role_rights WHERE tenant_id=$1 AND role_id=$2", a.tenant, id); err != nil {
		return err
	}
	for phase, right := range c.Rights {
		if right != "read" && right != "write" {
			return access.ErrInput
		}
		tag, err := tx.Exec(ctx, `INSERT INTO org_role_rights SELECT tenant_id,$2,id,$4 FROM organization_phases WHERE tenant_id=$1 AND id=$3`, a.tenant, id, phase, right == "write")
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return access.ErrInput
		}
	}
	return nil
}
