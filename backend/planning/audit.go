package planning

import (
	"context"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

// Each project's history sees the part of a shared node visible in that project.
func nodeViews(ctx context.Context, tx pgx.Tx, tenant, id string) (map[string]Node, error) {
	views := map[string]Node{}
	if id == "" {
		return views, nil
	}
	rows, err := tx.Query(ctx, `SELECT f.project_id::text,f.id::text,coalesce(p.id::text,''),f.kind,f.name,f.address,f.revision,f.direct,nullif(f.details,'{}'),coalesce(f.system_type_id::text,'')
 FROM project_facilities f LEFT JOIN project_facilities p ON (p.tenant_id,p.project_id,p.id)=(f.tenant_id,f.project_id,f.parent_id) WHERE f.tenant_id=$1 AND f.id=$2`, tenant, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var project string
		var n Node
		if err := rows.Scan(&project, &n.ID, &n.Parent, &n.Kind, &n.Name, &n.Address, &n.Revision, &n.Direct, &n.Details, &n.SystemType); err != nil {
			return nil, err
		}
		views[project] = n
	}
	return views, rows.Err()
}
func nodeHistory(ctx context.Context, tx pgx.Tx, a access.Actor, r Result, action string, old map[string]Node) error {
	now, err := nodeViews(ctx, tx, a.Tenant, r.ID)
	if err != nil {
		return err
	}
	projects := map[string]bool{}
	for p := range old {
		projects[p] = true
	}
	for p := range now {
		projects[p] = true
	}
	for project := range projects {
		var before, after any
		if n, ok := old[project]; ok {
			before = n
		}
		if n, ok := now[project]; ok {
			after = n
		}
		a.Project = project
		kind := "facility"
		if action == "node.link" || action == "node.unlink" {
			kind = "link"
		}
		if err = history(ctx, tx, a, r.ID, kind, action, r.Revision, before, after); err != nil {
			return err
		}
	}
	return nil
}
