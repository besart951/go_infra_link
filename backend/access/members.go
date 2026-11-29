package access

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type PhaseGrant struct {
	Phase    string `json:"phase"`
	CanWrite bool   `json:"canWrite"`
}

// A nil phase list grants access across phases. An explicit empty list grants none.
type MemberChange struct {
	Role   string        `json:"role"`
	Phases *[]PhaseGrant `json:"phases"`
}
type Member struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

func (s Store) Members(ctx context.Context, token, project string) ([]Member, error) {
	var members []Member
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if a.Role != "owner" || !a.CanWrite {
			return ErrDenied
		}
		rows, err := tx.Query(ctx, `SELECT i.id::text,i.email,m.role FROM project_members m JOIN identities i ON m.person_id=i.id
   WHERE m.tenant_id=$1 AND m.project_id=$2 ORDER BY i.email,i.id`, a.Tenant, project)
		if err != nil {
			return err
		}
		members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
		return err
	})
	return members, err
}

func (s Store) ChangeMember(ctx context.Context, token, project, person string, change MemberChange) error {
	if change.Role != "editor" && change.Role != "reader" && change.Role != "removed" {
		return ErrInput
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := projectScope(ctx, tx, token, project, true)
		if err != nil {
			return err
		}
		if a.Role != "owner" || !a.CanWrite {
			return ErrDenied
		}
		var target string
		err = tx.QueryRow(ctx, "SELECT person_id::text FROM project_members WHERE tenant_id=$1 AND project_id=$2 AND person_id::text=$3 AND role<>'owner' FOR UPDATE", a.Tenant, project, person).Scan(&target)
		if err == pgx.ErrNoRows {
			return ErrDenied
		}
		if err != nil {
			return err
		}
		if change.Role == "removed" {
			_, err = tx.Exec(ctx, "DELETE FROM project_members WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3", a.Tenant, project, target)
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE project_members SET role=$4,restrict_phases=$5 WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3", a.Tenant, project, target, change.Role, change.Phases != nil); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM phase_grants WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3", a.Tenant, project, target); err != nil {
			return err
		}
		if change.Phases != nil {
			seen := map[string]bool{}
			for _, g := range *change.Phases {
				if g.Phase == "" || len(g.Phase) > 100 || seen[g.Phase] {
					return ErrInput
				}
				seen[g.Phase] = true
				if _, err = tx.Exec(ctx, "INSERT INTO phase_grants VALUES($1,$2,$3,$4,$5)", a.Tenant, project, target, g.Phase, g.CanWrite); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
