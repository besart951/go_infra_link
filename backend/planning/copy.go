package planning

import (
	"context"
	"fmt"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

// CopyCabinet clones a visible subtree and its project-owned devices atomically.
// Its caller commits this transaction together with the durable job result.
func CopyCabinet(ctx context.Context, tx pgx.Tx, key []byte, source, target, cabinet, parent, job string) error {
	from, err := access.ScopeHash(ctx, tx, key, source)
	if err != nil {
		return err
	}
	to, err := access.ScopeHash(ctx, tx, key, target)
	if err != nil {
		return err
	}
	if !from.CanWrite || !to.CanWrite || from.Tenant != to.Tenant {
		return access.ErrDenied
	}
	if err = lockStructure(ctx, tx, from.Tenant); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "SELECT project_id FROM project_streams WHERE tenant_id=$1 AND project_id IN ($2,$3) ORDER BY project_id FOR UPDATE", from.Tenant, source, target); err != nil {
		return err
	}
	var size int
	if err = tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM project_facilities WHERE tenant_id=$1 AND project_id=$2)+(SELECT count(*) FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2)", from.Tenant, source).Scan(&size); err != nil {
		return err
	}
	if size > 5000 {
		return access.ErrInput
	}
	root, err := getNode(ctx, tx, from, cabinet)
	if err != nil {
		return err
	}
	building, err := getNode(ctx, tx, to, parent)
	if err != nil {
		return err
	}
	if root.Kind != "cabinet" || building.Kind != "building" {
		return access.ErrInput
	}
	type child struct {
		ID, Parent, Kind, Name, Address, SystemType string
		Details                                     *StructureDetails
	}
	nodes, err := collect[child](ctx, tx, `WITH RECURSIVE tree AS (SELECT id,parent_id,kind,name,address,system_type_id,details,1 AS depth FROM facility_nodes WHERE tenant_id=$1 AND id=$2
 UNION ALL SELECT n.id,n.parent_id,n.kind,n.name,n.address,n.system_type_id,n.details,t.depth+1 FROM tree t JOIN facility_nodes n ON n.parent_id=t.id WHERE n.tenant_id=$1)
 SELECT id::text,parent_id::text,kind,name,address,coalesce(system_type_id::text,''),nullif(details,'{}') FROM tree ORDER BY depth,id`, from.Tenant, cabinet)
	if err != nil {
		return err
	}
	mapping := map[string]string{root.Parent: parent}
	for _, n := range nodes {
		// The copied cabinet receives the next available number in its destination.
		if n.Kind == "cabinet" && n.Details != nil {
			n.Details.Number = ""
		}
		dest, err := nodeChangeKey(ctx, tx, key, to, Change{Action: "node.create", Kind: n.Kind, Name: n.Name, Address: n.Address, Parent: mapping[n.Parent], Details: n.Details, SystemType: n.SystemType})
		if err != nil {
			return err
		}
		mapping[n.ID] = dest.ID
	}
	for _, n := range nodes {
		if n.Kind != "system" {
			continue
		}
		devices, err := collect[Assignment](ctx, tx, "SELECT "+assignFields+" FROM project_device_assignments WHERE tenant_id=$1 AND project_id=$2 AND system_id=$3 ORDER BY device_id", from.Tenant, source, n.ID)
		if err != nil {
			return err
		}
		for _, d := range devices {
			var values map[string]string
			if err = tx.QueryRow(ctx, "SELECT fields FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id=$3", from.Tenant, source, d.Device).Scan(&values); err != nil {
				return err
			}
			prefix := []rune(values["designation"])
			if len(prefix) > 135 {
				prefix = prefix[:135]
			}
			values["designation"] = string(prefix) + "-" + job[:8] + "-" + d.Device[:8]
			added, err := editor.CreateTxHash(ctx, tx, key, target, editor.NewRow{Kind: "device", Values: values, OperationID: job + ":" + d.Device})
			if err != nil {
				return err
			}
			children, err := tx.Query(ctx, "SELECT fields FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND parent_id=$3 ORDER BY id", from.Tenant, source, d.Device)
			if err != nil {
				return err
			}
			objects, err := pgx.CollectRows(children, pgx.RowTo[map[string]string])
			if err != nil {
				return err
			}
			for i, object := range objects {
				if _, err = editor.CreateTxHash(ctx, tx, key, target, editor.NewRow{Kind: "bacnet", ParentID: added.Row.ID, Values: object, OperationID: fmt.Sprintf("%s:%s:%d", job, d.Device, i)}); err != nil {
					return err
				}
			}
			if _, err = assign(ctx, tx, to, Change{Action: "device.assign", ID: added.Row.ID, Parent: mapping[n.ID], Type: d.Type, Alarm: d.Alarm}); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO copied_devices(tenant_id,project_id,device_id,source_project_id,source_device_id,job_id) VALUES($1,$2,$3,$4,$5,$6)", from.Tenant, target, added.Row.ID, source, d.Device, job); err != nil {
				return err
			}
		}
	}
	return nil
}
