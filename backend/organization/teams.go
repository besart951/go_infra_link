package organization

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

func teamChange(ctx context.Context, tx pgx.Tx, a actor, c Command) error {
	if c.Action == "team.create" || c.Action == "team.update" {
		if !validName(c.Name, 200) {
			return invalidField("name")
		}
		if utf8.RuneCountInString(c.Description) > 10000 {
			return invalidField("description")
		}
	}
	if c.Action == "team.create" {
		if !a.admin {
			return access.ErrDenied
		}
		var id string
		err := tx.QueryRow(ctx, "INSERT INTO org_teams(tenant_id,name,description) VALUES($1,$2,$3) RETURNING id", a.tenant, c.Name, c.Description).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO org_team_members VALUES($1,$2,$3,'owner')", a.tenant, id, a.person)
		return err
	}
	var mine string
	var version int64
	err := tx.QueryRow(ctx, `SELECT t.version,coalesce(m.role,'') FROM org_teams t LEFT JOIN org_team_members m
 ON (m.tenant_id,m.team_id,m.person_id)=(t.tenant_id,t.id,$3::uuid) WHERE t.tenant_id=$1 AND t.id::text=$2 FOR UPDATE OF t`, a.tenant, c.ID, a.person).Scan(&version, &mine)
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrDenied
	}
	if err != nil {
		return err
	}
	owner := a.admin || mine == "owner"
	if !owner && mine != "manager" {
		return access.ErrDenied
	}
	if version != c.Version {
		return errConflict
	}
	switch c.Action {
	case "team.update":
		return changed(tx.Exec(ctx, "UPDATE org_teams SET name=$3,description=$4,version=version+1 WHERE tenant_id=$1 AND id=$2", a.tenant, c.ID, c.Name, c.Description))
	case "team.delete":
		if !owner {
			return access.ErrDenied
		}
		return changed(tx.Exec(ctx, "DELETE FROM org_teams WHERE tenant_id=$1 AND id=$2", a.tenant, c.ID))
	case "team.member", "team.remove":
		var previous string
		err := tx.QueryRow(ctx, `SELECT coalesce((SELECT role FROM org_team_members WHERE tenant_id=m.tenant_id AND person_id=m.person_id AND team_id=$3),'')
  FROM memberships m WHERE tenant_id=$1 AND person_id::text=$2 FOR SHARE`, a.tenant, c.Person, c.ID).Scan(&previous)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrDenied
		}
		if err != nil {
			return err
		}
		role := c.TeamRole
		if c.Action == "team.remove" {
			role = ""
		} else if role != "owner" && role != "manager" && role != "member" {
			return access.ErrInput
		}
		if (role == "owner" || previous == "owner") && !owner {
			return access.ErrDenied
		}
		if previous == "owner" && role != "owner" {
			var other bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM org_team_members WHERE tenant_id=$1 AND team_id=$2 AND role='owner' AND person_id<>$3)", a.tenant, c.ID, c.Person).Scan(&other); err != nil {
				return err
			}
			if !other {
				return errLastOwner
			}
		}
		if role == "" {
			_, err = tx.Exec(ctx, "DELETE FROM org_team_members WHERE tenant_id=$1 AND team_id=$2 AND person_id=$3", a.tenant, c.ID, c.Person)
		} else {
			_, err = tx.Exec(ctx, "INSERT INTO org_team_members VALUES($1,$2,$3,$4) ON CONFLICT(tenant_id,team_id,person_id) DO UPDATE SET role=excluded.role", a.tenant, c.ID, c.Person, role)
		}
		if err != nil {
			return err
		}
		return changed(tx.Exec(ctx, "UPDATE org_teams SET version=version+1 WHERE tenant_id=$1 AND id=$2", a.tenant, c.ID))
	default:
		return access.ErrInput
	}
}
