package access

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

type CustomerStart struct{ Reference, Email, Company, Project string }
type Destination struct {
	Tenant  string `json:"tenantId"`
	Project string `json:"projectId"`
}

// ProvisionCustomer is called by trusted provisioning and confirmed purchases.
// The same reference identifies a single company and initial project across retries.
func ProvisionCustomer(ctx context.Context, tx pgx.Tx, start CustomerStart) (Destination, error) {
	var dest Destination
	email, err := emailAddress(start.Email)
	if err != nil || strings.TrimSpace(start.Company) == "" || strings.TrimSpace(start.Project) == "" || strings.TrimSpace(start.Reference) == "" {
		return dest, ErrInput
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,2101))", email); err != nil {
		return dest, err
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,2102))", start.Reference); err != nil {
		return dest, err
	}
	var previousEmail string
	err = tx.QueryRow(ctx, "SELECT tenant_id::text,project_id::text,email FROM customer_starts WHERE reference=$1", start.Reference).Scan(&dest.Tenant, &dest.Project, &previousEmail)
	if err == nil {
		if previousEmail != email {
			return dest, ErrInput
		}
		return dest, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return dest, err
	}
	if err = tx.QueryRow(ctx, "INSERT INTO tenants(id,name) VALUES(gen_random_uuid(),$1) RETURNING id::text", start.Company).Scan(&dest.Tenant); err != nil {
		return dest, err
	}
	if err = tx.QueryRow(ctx, "INSERT INTO projects(tenant_id,id,name) VALUES($1,gen_random_uuid(),$2) RETURNING id::text", dest.Tenant, start.Project).Scan(&dest.Project); err != nil {
		return dest, err
	}
	if _, err = tx.Exec(ctx, "SELECT seed_editor_example($1,$2)", dest.Tenant, dest.Project); err != nil {
		return dest, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO customer_starts(reference,email,tenant_id,project_id) VALUES($1,$2,$3,$4)", start.Reference, email, dest.Tenant, dest.Project); err != nil {
		return dest, err
	}
	var people []string
	if err = tx.QueryRow(ctx, "SELECT ARRAY(SELECT id::text FROM identities WHERE email=$1 LIMIT 2)", email).Scan(&people); err != nil {
		return dest, err
	}
	if len(people) > 1 {
		return dest, ErrInput
	}
	if len(people) == 1 {
		err = claimCustomerStarts(ctx, tx, email, people[0])
	}
	return dest, err
}
func claimCustomerStarts(ctx context.Context, tx pgx.Tx, email, person string) error {
	// The caller holds the email advisory lock. A claim and all grants commit together.
	rows, err := tx.Query(ctx, "UPDATE customer_starts SET claimed_by=$2 WHERE email=$1 AND claimed_by IS NULL RETURNING tenant_id::text,project_id::text", email, person)
	if err != nil {
		return err
	}
	grants, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Destination])
	if err != nil {
		return err
	}
	for _, g := range grants {
		if _, err = tx.Exec(ctx, "INSERT INTO memberships VALUES($1,$2) ON CONFLICT DO NOTHING", g.Tenant, person); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO project_members(tenant_id,project_id,person_id,role) VALUES($1,$2,$3,'owner')", g.Tenant, g.Project, person); err != nil {
			return err
		}
	}
	return nil
}
