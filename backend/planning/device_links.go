package planning

import (
	"context"
	"errors"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

type DeviceLink struct {
	Device    string `json:"deviceId"`
	Project   string `json:"projectId"`
	Name      string `json:"name"`
	Direct    bool   `json:"direct"`
	Inherited bool   `json:"inherited"`
}

func (s Store) DeviceLinks(ctx context.Context, token, project string) ([]DeviceLink, error) {
	var links []DeviceLink
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		links, err = deviceLinks(ctx, tx, a)
		return err
	})
	return links, err
}
func (s Store) DeviceLink(ctx context.Context, token, project string, c Change) (Result, error) {
	var out Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		target, err := access.Scope(ctx, tx, token, c.Project)
		if err != nil {
			return err
		}
		if !a.CanWrite || !target.CanWrite || a.Role != "owner" || target.Role != "owner" {
			return access.ErrDenied
		}
		if err := editor.LockEquipment(ctx, tx, a.Tenant); err != nil {
			return err
		}
		out, err = idempotent(ctx, tx, a, c.Operation, c, func() (Result, error) {
			var revision int64
			if err := tx.QueryRow(ctx, "SELECT revision FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND kind='device'", a.Tenant, project, c.ID).Scan(&revision); err != nil {
				return Result{}, notFound(err)
			}
			if revision != c.Revision {
				return Result{}, ErrConflict
			}
			direct := c.Action == "device.link"
			if !direct && c.Action != "device.unlink" {
				return Result{}, access.ErrInput
			}
			// Lock the physical row through the caller's scoped lookup and prevent
			// stale destination tabs from relinking a device after another change.
			var previous bool
			err := tx.QueryRow(ctx, "SELECT direct FROM project_devices WHERE tenant_id=$1 AND project_id=$2 AND device_id=$3", a.Tenant, c.Project, c.ID).Scan(&previous)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Result{}, err
			}
			if !direct && !previous {
				return Result{}, access.ErrInput
			}
			if _, err := tx.Exec(ctx, `INSERT INTO device_project_overrides(tenant_id,project_id,device_id,direct) VALUES($1,$2,$3,$4)
   ON CONFLICT(tenant_id,project_id,device_id) DO UPDATE SET direct=excluded.direct`, a.Tenant, c.Project, c.ID, direct); err != nil {
				return Result{}, err
			}
			var visible bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_devices WHERE tenant_id=$1 AND device_id=$2)", a.Tenant, c.ID).Scan(&visible); err != nil {
				return Result{}, err
			}
			if !visible {
				return Result{}, InUse{1}
			}
			if _, err := tx.Exec(ctx, "UPDATE editor_rows SET revision=revision+1 WHERE tenant_id=$1 AND id=$2", a.Tenant, c.ID); err != nil {
				return Result{}, err
			}
			if _, err := tx.Exec(ctx, `SELECT invalidate_editor_stream(s.tenant_id,s.project_id) FROM project_streams s WHERE tenant_id=$1 AND (project_id=$2 OR
    EXISTS(SELECT 1 FROM project_devices d WHERE (d.tenant_id,d.project_id)=(s.tenant_id,s.project_id) AND d.device_id=$3))`, a.Tenant, c.Project, c.ID); err != nil {
				return Result{}, err
			}
			record := a
			record.Project = c.Project
			return Result{c.ID, revision + 1}, history(ctx, tx, record, c.ID, "device_link", c.Action, revision+1, previous, direct)
		})
		return err
	})
	return out, err
}

func deviceLinks(ctx context.Context, tx pgx.Tx, a access.Actor) ([]DeviceLink, error) {
	return collect[DeviceLink](ctx, tx, `SELECT other.device_id::text,other.project_id::text,p.name,other.direct,other.inherited
  FROM project_devices current JOIN project_devices other USING(tenant_id,device_id)
  JOIN project_access p ON (p.tenant_id,p.project_id,p.person_id)=(other.tenant_id,other.project_id,$3::uuid)
  WHERE current.tenant_id=$1 AND current.project_id=$2 ORDER BY other.device_id,p.name,other.project_id`, a.Tenant, a.Project, a.Person)
}
