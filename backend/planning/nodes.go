package planning

import (
	"context"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"maps"
	"slices"
)

var parentKind = map[string]string{"building": "", "cabinet": "building", "controller": "cabinet", "system": "controller"}

func getNode(ctx context.Context, tx pgx.Tx, a access.Actor, id string) (Node, error) {
	var n Node
	err := tx.QueryRow(ctx, "SELECT "+nodeFields+" FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3", a.Tenant, a.Project, id).Scan(&n.ID, &n.Parent, &n.Kind, &n.Name, &n.Address, &n.Revision, &n.Direct, &n.Details, &n.SystemType)
	return n, notFound(err)
}

// Updating a shared ancestor also changes every project that directly links a
// descendant. Require current write authority throughout the affected subtree.
func subtreeRights(ctx context.Context, tx pgx.Tx, key []byte, a access.Actor, node string) error {
	rows, err := tx.Query(ctx, `WITH RECURSIVE subtree(id) AS (SELECT $2::uuid UNION ALL SELECT n.id FROM facility_nodes n JOIN subtree s ON n.parent_id=s.id WHERE n.tenant_id=$1)
 SELECT DISTINCT f.project_id::text FROM project_facilities f JOIN subtree s ON s.id=f.id WHERE f.tenant_id=$1 ORDER BY f.project_id::text`, a.Tenant, node)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		scope, err := access.ScopeHash(ctx, tx, key, id)
		if err != nil {
			return err
		}
		if !scope.CanWrite {
			return access.ErrDenied
		}
	}
	return nil
}
func nodeChange(ctx context.Context, tx pgx.Tx, token string, a access.Actor, c Change) (Result, error) {
	return nodeChangeKey(ctx, tx, access.Digest(token), a, c)
}
func nodeChangeKey(ctx context.Context, tx pgx.Tx, key []byte, a access.Actor, c Change) (Result, error) {
	var result Result
	var old Node
	var err error
	if c.Action != "node.create" {
		old, err = getNode(ctx, tx, a, c.ID)
		if err != nil {
			return result, err
		}
		if old.Revision != c.Revision {
			return result, ErrConflict
		}
	}
	prior, err := nodeViews(ctx, tx, a.Tenant, old.ID)
	if err != nil {
		return result, err
	}
	if c.Action == "node.link" || c.Action == "node.unlink" {
		dest, err := access.ScopeHash(ctx, tx, key, c.Project)
		if err != nil {
			return result, err
		}
		if a.Role != "owner" || dest.Role != "owner" || !dest.CanWrite {
			return result, access.ErrDenied
		}
		if c.Action == "node.link" {
			if err = subtreeRights(ctx, tx, key, a, old.ID); err != nil {
				return result, err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO facility_links VALUES($1,$2,$3) ON CONFLICT DO NOTHING", a.Tenant, c.Project, old.ID); err != nil {
				return result, err
			}
		} else {
			tag, err := tx.Exec(ctx, "DELETE FROM facility_links WHERE tenant_id=$1 AND project_id=$2 AND node_id=$3", a.Tenant, c.Project, old.ID)
			if err != nil {
				return result, err
			}
			if tag.RowsAffected() != 1 {
				return result, access.ErrInput
			}
			var orphan bool
			err = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM project_facilities WHERE tenant_id=$1 AND id=$2)
   OR EXISTS(SELECT 1 FROM device_assignments d WHERE d.tenant_id=$1 AND d.project_id=$3 AND d.system_id IS NOT NULL AND NOT EXISTS
    (SELECT 1 FROM project_facilities f WHERE (f.tenant_id,f.project_id,f.id)=(d.tenant_id,d.project_id,d.system_id)))`, a.Tenant, old.ID, c.Project).Scan(&orphan)
			if err != nil {
				return result, err
			}
			if orphan {
				return result, InUse{1}
			}
		}
		err = tx.QueryRow(ctx, "UPDATE facility_nodes SET revision=revision+1 WHERE tenant_id=$1 AND id=$2 RETURNING revision", a.Tenant, old.ID).Scan(&result.Revision)
		result.ID = old.ID
		if err != nil {
			return result, err
		}
		if _, err = tx.Exec(ctx, "SELECT invalidate_editor_stream($1,$2)", a.Tenant, c.Project); err != nil {
			return result, err
		}
		return result, nodeHistory(ctx, tx, a, result, c.Action, prior)
	}
	if old.ID != "" {
		if err = subtreeRights(ctx, tx, key, a, old.ID); err != nil {
			return result, err
		}
	}
	if c.Action == "node.delete" {
		var count int
		err = tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM facility_nodes WHERE tenant_id=$1 AND parent_id=$2)+(SELECT count(*) FROM device_assignments WHERE tenant_id=$1 AND system_id=$2)+(SELECT count(*) FROM template_versions WHERE tenant_id=$1 AND body->'assignment'->>'systemId'=$2::uuid::text)", a.Tenant, old.ID).Scan(&count)
		if err != nil {
			return result, err
		}
		if count > 0 {
			return result, InUse{count}
		}
		if _, err = tx.Exec(ctx, "DELETE FROM facility_nodes WHERE tenant_id=$1 AND id=$2", a.Tenant, old.ID); err != nil {
			return result, err
		}
		result = Result{old.ID, old.Revision + 1}
		if old.ID != "" && old.Parent != c.Parent {
			if _, err := tx.Exec(ctx, `SELECT invalidate_editor_stream(s.tenant_id,s.project_id) FROM project_streams s WHERE tenant_id=$1 AND
   (project_id=ANY($2::uuid[]) OR EXISTS(SELECT 1 FROM project_facilities f WHERE (f.tenant_id,f.project_id)=(s.tenant_id,s.project_id) AND f.id=$3))`, a.Tenant, slices.Collect(maps.Keys(prior)), result.ID); err != nil {
				return result, err
			}
		}
		return result, nodeHistory(ctx, tx, a, result, c.Action, prior)
	}
	kind := c.Kind
	if old.ID != "" {
		kind = old.Kind
	}
	if c.Details == nil && c.Action != "node.restore" {
		c.Details, c.SystemType = old.Details, old.SystemType
	}
	required, ok := parentKind[kind]
	if !ok || !textOK(c.Name) || (kind != "controller" && c.Address != "") {
		return result, access.ErrInput
	}
	if !addressOK(c.Address) {
		return result, invalidStructure("address")
	}
	if required == "" {
		if c.Parent != "" {
			return result, access.ErrInput
		}
	} else {
		parent, err := getNode(ctx, tx, a, c.Parent)
		if err != nil {
			return result, err
		}
		if parent.Kind != required {
			return result, access.ErrInput
		}
		if err = subtreeRights(ctx, tx, key, a, parent.ID); err != nil {
			return result, err
		}
	}
	if err = prepareStructure(ctx, tx, a.Tenant, kind, old.ID, &c); err != nil {
		return result, err
	}
	if old.ID == "" {
		err = tx.QueryRow(ctx, "INSERT INTO facility_nodes(tenant_id,parent_id,kind,name,address,details,system_type_id) VALUES($1,NULLIF($2,'')::uuid,$3,$4,$5,coalesce($6::jsonb,'{}'),NULLIF($7,'')::uuid) RETURNING id::text,revision", a.Tenant, c.Parent, kind, c.Name, c.Address, structureJSON(c.Details), c.SystemType).Scan(&result.ID, &result.Revision)
		if err != nil {
			return result, err
		}
		if c.Parent == "" {
			_, err = tx.Exec(ctx, "INSERT INTO facility_links VALUES($1,$2,$3)", a.Tenant, a.Project, result.ID)
		}
	} else {
		err = tx.QueryRow(ctx, "UPDATE facility_nodes SET parent_id=NULLIF($3,'')::uuid,name=$4,address=$5,details=coalesce($6::jsonb,'{}'),system_type_id=NULLIF($7,'')::uuid,revision=revision+1 WHERE tenant_id=$1 AND id=$2 RETURNING id::text,revision", a.Tenant, old.ID, c.Parent, c.Name, c.Address, structureJSON(c.Details), c.SystemType).Scan(&result.ID, &result.Revision)
	}
	if err != nil {
		return result, err
	}
	// Moving a subtree must leave every previously assigned device's system visible.
	if old.ID != "" && old.Parent != c.Parent {
		var broken bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM device_assignments d WHERE d.tenant_id=$1 AND d.system_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM project_facilities f WHERE (f.tenant_id,f.project_id,f.id)=(d.tenant_id,d.project_id,d.system_id)))`, a.Tenant).Scan(&broken)
		if err != nil {
			return result, err
		}
		if broken {
			return result, InUse{1}
		}
	}
	if c.Action == "node.link" || c.Action == "node.unlink" {
		if _, err := tx.Exec(ctx, "SELECT invalidate_editor_stream($1,$2)", a.Tenant, c.Project); err != nil {
			return result, err
		}
	} else if old.ID != "" && old.Parent != c.Parent && c.Action != "node.delete" {
		if _, err := tx.Exec(ctx, `SELECT invalidate_editor_stream(s.tenant_id,s.project_id) FROM project_streams s WHERE tenant_id=$1 AND
   (project_id=ANY($2::uuid[]) OR EXISTS(SELECT 1 FROM project_facilities f WHERE (f.tenant_id,f.project_id)=(s.tenant_id,s.project_id) AND f.id=$3))`, a.Tenant, slices.Collect(maps.Keys(prior)), result.ID); err != nil {
			return result, err
		}
	}
	return result, nodeHistory(ctx, tx, a, result, c.Action, prior)
}
