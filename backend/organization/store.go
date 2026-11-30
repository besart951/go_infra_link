// Package organization owns a company's teams, role policies and project participation.
package organization

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }
type actor struct {
	tenant, person string
	admin          bool
}
type Command struct {
	Action      string            `json:"action"`
	ID          string            `json:"id,omitempty"`
	Version     int64             `json:"version,omitempty"`
	Name        string            `json:"name,omitempty"`
	Description string            `json:"description,omitempty"`
	Person      string            `json:"personId,omitempty"`
	TeamRole    string            `json:"teamRole,omitempty"`
	Phase       string            `json:"phaseId,omitempty"`
	Rights      map[string]string `json:"rights,omitempty"`
	Roles       *[]string         `json:"roleIds"`
	Team        string            `json:"teamId,omitempty"`
	AccessRole  string            `json:"accessRole,omitempty"`
}
type Seats struct {
	Additional int  `json:"additionalSeats"`
	Available  *int `json:"availableSeats"`
}

var errConflict = errors.New("revision_conflict")
var errLastOwner = errors.New("last_owner")
var errInUse = errors.New("in_use")

func scope(ctx context.Context, tx pgx.Tx, token, tenant string) (actor, error) {
	var a actor
	err := tx.QueryRow(ctx, `SELECT coalesce(s.tenant_id::text,''),s.person_id::text,coalesce(m.administer,false)
 FROM sessions s LEFT JOIN memberships m USING(tenant_id,person_id) WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() FOR SHARE OF s`, access.Digest(token)).Scan(&a.tenant, &a.person, &a.admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, access.ErrSession
	}
	if err != nil {
		return a, err
	}
	if tenant == "" || a.tenant != tenant {
		return a, access.ErrDenied
	}
	var member bool
	err = tx.QueryRow(ctx, "SELECT administer FROM memberships WHERE tenant_id=$1 AND person_id=$2 FOR SHARE", tenant, a.person).Scan(&member)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, access.ErrDenied
	}
	a.admin = member
	return a, err
}
func validName(v string, n int) bool {
	return strings.TrimSpace(v) != "" && strings.TrimSpace(v) == v && utf8.RuneCountInString(v) <= n && !strings.ContainsFunc(v, unicode.IsControl)
}
func changed(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errConflict
	}
	return nil
}
func (s Store) Change(ctx context.Context, token, tenant, project string, c Command) (*Seats, error) {
	var seats *Seats
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// One company edit at a time also makes team snapshots and seat previews deterministic.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,7301))", tenant); err != nil {
			return err
		}
		a, err := scope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(c.Action, "team."):
			err = teamChange(ctx, tx, a, c)
		case strings.HasPrefix(c.Action, "role."), strings.HasPrefix(c.Action, "phase."):
			if !a.admin {
				return access.ErrDenied
			}
			err = policyChange(ctx, tx, a, c)
		case strings.HasPrefix(c.Action, "project."):
			seats, err = projectChange(ctx, tx, token, project, a, c)
		default:
			return access.ErrInput
		}
		if err != nil || c.Action == "project.preview" {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO organization_audit(tenant_id,actor_id,action,command) VALUES($1,$2,$3,jsonb_build_object('projectId',$4::text,'change',$5::jsonb))`, tenant, a.person, c.Action, project, c)
		return err
	})
	return seats, err
}

type State struct {
	CanAdmin bool            `json:"canAdmin"`
	Teams    json.RawMessage `json:"teams"`
	Roles    json.RawMessage `json:"roles"`
	Phases   json.RawMessage `json:"phases"`
	People   json.RawMessage `json:"people"`
	Project  json.RawMessage `json:"project,omitempty"`
}

func (s Store) State(ctx context.Context, token, tenant, project string) (State, error) {
	var out State
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := scope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		out.CanAdmin = a.admin
		manage := false
		if project != "" {
			p, err := access.Scope(ctx, tx, token, project)
			if err != nil {
				return err
			}
			manage = p.Role == "owner" && p.CanWrite
			err = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'phaseId',phase,'phaseName',(SELECT name FROM organization_phases ph WHERE ph.tenant_id=p.tenant_id AND ph.id=p.phase),'canManage',$3::bool,'members',
    CASE WHEN $3 THEN coalesce((SELECT jsonb_agg(jsonb_build_object('personId',m.person_id,'role',m.role,'roleIds',
    CASE WHEN s.person_id IS NOT NULL THEN ARRAY(SELECT role_id FROM project_role_assignments ar WHERE (ar.tenant_id,ar.project_id,ar.person_id)=(m.tenant_id,m.project_id,m.person_id) ORDER BY role_id) END) ORDER BY m.person_id)
    FROM project_members m LEFT JOIN project_role_scopes s USING(tenant_id,project_id,person_id)
    WHERE (m.tenant_id,m.project_id)=(p.tenant_id,p.id)),'[]') ELSE '[]' END)
    FROM projects p WHERE tenant_id=$1 AND id=$2`, tenant, project, manage).Scan(&out.Project)
			if err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, stateQuery, tenant, a.person, a.admin, manage).Scan(&out.Teams, &out.Roles, &out.Phases, &out.People)
	})
	return out, err
}

const stateQuery = `
WITH teams AS (
 SELECT t.*,coalesce(m.role,'') AS my_role FROM org_teams t LEFT JOIN org_team_members m
 ON (m.tenant_id,m.team_id,m.person_id)=(t.tenant_id,t.id,$2::uuid)
 WHERE t.tenant_id=$1 AND ($3 OR m.person_id IS NOT NULL)
), visible_people AS (
 SELECT person_id FROM memberships WHERE tenant_id=$1 AND
 ($3 OR $4 OR EXISTS(SELECT 1 FROM teams WHERE my_role IN ('owner','manager'))
 OR person_id IN (SELECT m.person_id FROM org_team_members m JOIN teams t ON t.id=m.team_id AND t.tenant_id=m.tenant_id))
)
SELECT
 coalesce((SELECT jsonb_agg(jsonb_build_object('id',t.id,'name',t.name,'description',t.description,'version',t.version,
 'myRole',t.my_role,'members',coalesce((SELECT jsonb_agg(jsonb_build_object('personId',person_id,'role',role) ORDER BY person_id)
 FROM org_team_members WHERE tenant_id=t.tenant_id AND team_id=t.id),'[]')) ORDER BY t.name,t.id) FROM teams t),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('id',r.id,'name',r.name,'version',r.version,'archived',r.archived,'rights',
 coalesce((SELECT jsonb_object_agg(phase_id,CASE WHEN can_write THEN 'write' ELSE 'read' END) FROM org_role_rights WHERE tenant_id=r.tenant_id AND role_id=r.id),'{}')) ORDER BY name,id)
 FROM org_roles r WHERE tenant_id=$1 AND ($3 OR $4)),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'version',version) ORDER BY name,id)
 FROM organization_phases WHERE tenant_id=$1 AND ($3 OR $4)),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('id',i.id,'email',i.email) ORDER BY i.email,i.id) FROM visible_people p JOIN identities i ON i.id=p.person_id),'[]')`
