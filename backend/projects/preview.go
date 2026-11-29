package projects

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const previewTenant = "00000000-0000-4000-8000-000000000001"
const previewProject = "00000000-0000-4000-8000-000000000002"

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func SeedPreview(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,name,is_demo) VALUES ($1,'Demo-Planungsbüro',true) ON CONFLICT DO NOTHING", previewTenant); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO projects(tenant_id,id,name) SELECT id,$2,'Schulhaus Sonnenrain' FROM tenants WHERE id=$1 AND is_demo ON CONFLICT DO NOTHING", previewTenant, previewProject)
		return err
	})
}

// Preview only exposes the seeded development project; the caller cannot choose a tenant.
func Preview(ctx context.Context, pool *pgxpool.Pool) (Project, error) {
	var p Project
	err := pool.QueryRow(ctx, "SELECT p.id::text,p.name FROM projects p JOIN tenants t ON t.id=p.tenant_id WHERE t.is_demo AND t.id=$1 AND p.id=$2", previewTenant, previewProject).Scan(&p.ID, &p.Name)
	return p, err
}
