package organization

import (
	"context"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

func projectChange(ctx context.Context, tx pgx.Tx, token, project string, a actor, c Command) (*Seats, error) {
	p, err := access.MembershipScope(ctx, tx, token, project)
	if err != nil {
		return nil, err
	}
	if p.Role != "owner" || !p.CanWrite {
		return nil, access.ErrDenied
	}
	switch c.Action {
	case "project.phase":
		tag, err := tx.Exec(ctx, `UPDATE projects SET phase=$3 WHERE tenant_id=$1 AND id=$2 AND EXISTS(SELECT 1 FROM organization_phases WHERE tenant_id=$1 AND id=$3)`, a.tenant, project, c.Phase)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, access.ErrInput
		}
		return nil, nil
	case "project.remove":
		if c.Person == a.person {
			return nil, access.ErrDenied
		}
		tag, err := tx.Exec(ctx, "DELETE FROM project_members WHERE tenant_id=$1 AND project_id=$2 AND person_id::text=$3 AND role<>'owner'", a.tenant, project, c.Person)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, access.ErrDenied
		}
		return nil, nil
	case "project.assign", "project.preview":
	default:
		return nil, access.ErrInput
	}
	if (c.Team == "") == (c.Person == "") || c.AccessRole != "reader" && c.AccessRole != "editor" {
		return nil, access.ErrInput
	}
	if c.Roles != nil {
		if len(*c.Roles) > 20 {
			return nil, access.ErrInput
		}
		var matches int
		err := tx.QueryRow(ctx, "SELECT count(*) FROM org_roles WHERE tenant_id=$1 AND id::text=ANY($2) AND NOT archived", a.tenant, *c.Roles).Scan(&matches)
		if err != nil {
			return nil, err
		}
		if matches != len(*c.Roles) {
			return nil, access.ErrInput
		}
	}
	var people []string
	if c.Team != "" {
		var visible bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM org_teams t WHERE tenant_id=$1 AND id::text=$2 AND ($3 OR EXISTS(SELECT 1 FROM org_team_members tm
   WHERE (tm.tenant_id,tm.team_id,tm.person_id)=(t.tenant_id,t.id,$4::uuid))))`, a.tenant, c.Team, a.admin, a.person).Scan(&visible); err != nil {
			return nil, err
		}
		if !visible {
			return nil, access.ErrDenied
		}
	}
	err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT m.person_id::text FROM memberships m
 LEFT JOIN project_members pm ON (pm.tenant_id,pm.project_id,pm.person_id)=(m.tenant_id,$2::uuid,m.person_id)
 WHERE m.tenant_id=$1 AND m.person_id<>$3 AND coalesce(pm.role,'')<>'owner' AND
 (m.person_id::text=$4 OR EXISTS(SELECT 1 FROM org_team_members tm WHERE tm.tenant_id=m.tenant_id AND tm.person_id=m.person_id AND tm.team_id::text=$5))
 ORDER BY m.person_id)`, a.tenant, project, a.person, c.Person, c.Team).Scan(&people)
	if err != nil {
		return nil, err
	}
	if c.Person != "" && len(people) == 0 {
		return nil, access.ErrDenied
	}
	var seats Seats
	err = tx.QueryRow(ctx, `SELECT CASE WHEN $3='editor' THEN (SELECT count(*) FROM unnest($2::text[]) target
 WHERE NOT EXISTS(SELECT 1 FROM project_members WHERE tenant_id=$1 AND person_id::text=target AND role IN ('editor','owner'))) ELSE 0 END,
 (SELECT greatest(0,s.seat_limit-(SELECT count(*) FROM edit_seats WHERE tenant_id=s.tenant_id)) FROM company_subscriptions s WHERE tenant_id=$1)`, a.tenant, people, c.AccessRole).Scan(&seats.Additional, &seats.Available)
	if err != nil || c.Action == "project.preview" {
		return &seats, err
	}
	for _, id := range people {
		_, err := tx.Exec(ctx, `INSERT INTO project_members(tenant_id,project_id,person_id,role) VALUES($1,$2,$3,$4)
  ON CONFLICT(tenant_id,project_id,person_id) DO UPDATE SET role=excluded.role`, a.tenant, project, id, c.AccessRole)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM project_role_scopes WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3", a.tenant, project, id); err != nil {
			return nil, err
		}
		if c.Roles != nil {
			if _, err = tx.Exec(ctx, "INSERT INTO project_role_scopes VALUES($1,$2,$3)", a.tenant, project, id); err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO project_role_assignments SELECT $1,$2,$3,unnest($4::uuid[])", a.tenant, project, id, *c.Roles); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}
