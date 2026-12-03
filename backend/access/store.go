// Package access owns identities, active company selection and project permissions.
package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/mail"
	"strings"
)

var ErrSession = errors.New("session_required")
var ErrDenied = errors.New("access_denied")
var ErrInput = errors.New("invalid_input")
var ErrInvite = errors.New("invitation_invalid")

func Digest(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

type Store struct{ Pool *pgxpool.Pool }
type Identity struct{ Issuer, Subject, Email string }

type Tenant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	CanWrite bool   `json:"canWrite"`
	// Phase is the name of the project's active phase, empty if none.
	Phase string `json:"phase"`
}
type Workspace struct {
	Email     string    `json:"email"`
	TenantID  string    `json:"tenantId"`
	ProjectID string    `json:"projectId"`
	Tenants   []Tenant  `json:"tenants"`
	Projects  []Project `json:"projects"`
}

func emailAddress(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 254 {
		return "", ErrInput
	}
	return email, nil
}

// StartSession binds an externally verified identity and consumes its invitation atomically.
// The identity upsert serializes simultaneous first logins for the same subject.
func (s Store) StartSession(ctx context.Context, who Identity, invite []byte) (string, error) {
	email, err := emailAddress(who.Email)
	if err != nil || who.Issuer == "" || who.Subject == "" {
		return "", ErrInput
	}
	token := rand.Text()
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var person string
		var firstLogin bool
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,2101))", email); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO identities(issuer,subject,email) VALUES ($1,$2,$3)
   ON CONFLICT (issuer,subject) DO UPDATE SET email=excluded.email RETURNING id::text, old.id IS NULL`, who.Issuer, who.Subject, email).Scan(&person, &firstLogin)
		if err != nil {
			return err
		}
		if err = claimCustomerStarts(ctx, tx, email, person); err != nil {
			return err
		}
		var tenant, project string
		if len(invite) > 0 {
			tenant, project, err = accept(ctx, tx, invite, email, person)
		} else {
			var choices []string
			err = tx.QueryRow(ctx, "SELECT ARRAY(SELECT tenant_id::text FROM memberships WHERE person_id=$1 ORDER BY tenant_id)", person).Scan(&choices)
			if err == nil {
				switch len(choices) {
				case 0:
					// Only a newly created identity may receive a personal demo. A user who
					// lost all memberships must not regain access to any former company.
					if firstLogin {
						tenant, project, err = newDemo(ctx, tx, person)
					}
				case 1:
					tenant = choices[0]
				}
			}
			if err == nil {
				var assigned []Destination
				rows, loadErr := tx.Query(ctx, `SELECT c.tenant_id::text,c.project_id::text FROM customer_starts c JOIN project_access a
     ON (a.tenant_id,a.project_id,a.person_id)=(c.tenant_id,c.project_id,c.claimed_by)
     WHERE c.claimed_by=$1 AND c.opened_at IS NULL ORDER BY c.reference LIMIT 2`, person)
				if loadErr != nil {
					return loadErr
				}
				assigned, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Destination])
				if err == nil && len(assigned) == 1 {
					tenant, project = assigned[0].Tenant, assigned[0].Project
					_, err = tx.Exec(ctx, "UPDATE customer_starts SET opened_at=now() WHERE tenant_id=$1 AND claimed_by=$2", tenant, person)
				}
			}
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE expires_at<=now()"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO sessions(token_hash,person_id,tenant_id,project_id,expires_at)
    VALUES ($1,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,now()+interval '12 hours')`, Digest(token), person, tenant, project)
		return err
	})
	return token, err
}

func newDemo(ctx context.Context, tx pgx.Tx, person string) (string, string, error) {
	var tenant, project string
	err := tx.QueryRow(ctx, "INSERT INTO tenants(id,name,is_demo) VALUES(gen_random_uuid(),'Mein Demobüro',true) RETURNING id::text").Scan(&tenant)
	if err != nil {
		return "", "", err
	}
	err = tx.QueryRow(ctx, "INSERT INTO projects(tenant_id,id,name) VALUES($1,gen_random_uuid(),'Schulhaus Sonnenrain') RETURNING id::text", tenant).Scan(&project)
	if err != nil {
		return "", "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO memberships(tenant_id,person_id,administer) VALUES ($1,$2,true)", tenant, person); err != nil {
		return "", "", err
	}
	_, err = tx.Exec(ctx, "INSERT INTO project_members(tenant_id,project_id,person_id,role) VALUES($1,$2,$3,'owner')", tenant, project, person)
	if err == nil {
		_, err = tx.Exec(ctx, "SELECT seed_editor_example($1,$2)", tenant, project)
	}
	if err == nil {
		_, err = tx.Exec(ctx, "SELECT seed_company_templates($1,$2)", tenant, person)
	}
	return tenant, project, err
}

func accept(ctx context.Context, tx pgx.Tx, token []byte, email, person string) (string, string, error) {
	var tenant, project, role, accepted, creator string
	err := tx.QueryRow(ctx, `SELECT tenant_id::text,project_id::text,role,coalesce(accepted_by::text,''),creator_id::text
   FROM invitations WHERE token_hash=$1 AND email=$2 AND (recipient_id IS NULL OR recipient_id=$3) AND revoked_at IS NULL AND expires_at>now() FOR UPDATE`, token, email, person).
		Scan(&tenant, &project, &role, &accepted, &creator)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrInvite
	}
	if err != nil {
		return "", "", err
	}
	var permitted bool
	if accepted != "" {
		if accepted != person {
			return "", "", ErrInvite
		}
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_access WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3)", tenant, project, person).Scan(&permitted)
	} else {
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_access WHERE tenant_id=$1 AND project_id=$2 AND person_id=$3 AND role='owner' AND can_write)", tenant, project, creator).Scan(&permitted)
	}
	if err != nil {
		return "", "", err
	}
	if !permitted {
		return "", "", ErrInvite
	}
	if accepted == "" {
		if _, err = tx.Exec(ctx, "INSERT INTO memberships VALUES ($1,$2) ON CONFLICT DO NOTHING", tenant, person); err != nil {
			return "", "", err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO project_members(tenant_id,project_id,person_id,role) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", tenant, project, person, role); err != nil {
			return "", "", err
		}
		if _, err = tx.Exec(ctx, "UPDATE invitations SET accepted_by=$2 WHERE token_hash=$1", token, person); err != nil {
			return "", "", err
		}
	}
	return tenant, project, nil
}

// Actor is the scope of one authorized operation inside its caller's transaction.
type Actor struct {
	Person, Tenant, Project, Role string
	CanWrite                      bool
}

func Scope(ctx context.Context, tx pgx.Tx, token, project string) (Actor, error) {
	return projectScope(ctx, tx, Digest(token), project, false)
}
func MembershipScope(ctx context.Context, tx pgx.Tx, token, project string) (Actor, error) {
	return projectScope(ctx, tx, Digest(token), project, true)
}

// ScopeHash is for server-owned jobs that retain the session digest instead of a bearer token.
func ScopeHash(ctx context.Context, tx pgx.Tx, key []byte, project string) (Actor, error) {
	return projectScope(ctx, tx, key, project, false)
}
func projectScope(ctx context.Context, tx pgx.Tx, key []byte, project string, changingSeats bool) (Actor, error) {
	var actor Actor
	err := tx.QueryRow(ctx, `SELECT person_id::text,coalesce(tenant_id::text,'') FROM sessions
  WHERE token_hash=$1 AND expires_at>clock_timestamp() FOR SHARE`, key).Scan(&actor.Person, &actor.Tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return actor, ErrSession
	}
	if err != nil {
		return actor, err
	}
	if actor.Tenant == "" {
		return actor, ErrDenied
	}
	// A role-policy change fences requests before their authorization query. The
	// lock is shared by writers, readers and the bounded live-frame flush.
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,7301))", actor.Tenant); err != nil {
		return actor, err
	}
	actor.Project = project
	// A billing state change and an active writer serialize on the subscription.
	subscriptionLock := "SELECT tenant_id FROM company_subscriptions WHERE tenant_id=$1 FOR SHARE"
	if changingSeats {
		subscriptionLock = "SELECT tenant_id FROM company_subscriptions WHERE tenant_id=$1 FOR UPDATE"
	}
	if _, err = tx.Exec(ctx, subscriptionLock, actor.Tenant); err != nil {
		return actor, err
	}
	err = tx.QueryRow(ctx, `SELECT a.role,a.can_write FROM project_access a
  JOIN memberships m USING (tenant_id,person_id) JOIN project_members pm USING (tenant_id,person_id,project_id)
  JOIN projects p ON p.tenant_id=a.tenant_id AND p.id=a.project_id
  WHERE a.tenant_id=$1 AND a.person_id=$2 AND a.project_id::text=$3 FOR SHARE OF m,pm,p`, actor.Tenant, actor.Person, project).Scan(&actor.Role, &actor.CanWrite)
	if errors.Is(err, pgx.ErrNoRows) {
		return actor, ErrDenied
	}
	return actor, err
}

// TenantScope authorizes a company-level request. The browser names the tenant
// it shows, so a stale tab cannot act on a company selected in another tab.
// SessionScope authorizes the person in the company selected by the session.
func SessionScope(ctx context.Context, tx pgx.Tx, token string) (Actor, error) {
	return companyScope(ctx, tx, token, "")
}

// TenantScope authorizes a company action. The tenant the client names must be
// the session's company.
func TenantScope(ctx context.Context, tx pgx.Tx, token, tenant string) (Actor, error) {
	if tenant == "" {
		return Actor{}, ErrDenied
	}
	return companyScope(ctx, tx, token, tenant)
}

func companyScope(ctx context.Context, tx pgx.Tx, token, tenant string) (Actor, error) {
	var actor Actor
	err := tx.QueryRow(ctx, `SELECT person_id::text,coalesce(tenant_id::text,'') FROM sessions
  WHERE token_hash=$1 AND expires_at>clock_timestamp() FOR SHARE`, Digest(token)).Scan(&actor.Person, &actor.Tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return actor, ErrSession
	}
	if err != nil {
		return actor, err
	}
	if actor.Tenant == "" || tenant != "" && actor.Tenant != tenant {
		return actor, ErrDenied
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,7301))", actor.Tenant); err != nil {
		return actor, err
	}
	err = tx.QueryRow(ctx, "SELECT person_id::text FROM memberships WHERE tenant_id=$1 AND person_id=$2 FOR SHARE", actor.Tenant, actor.Person).Scan(&actor.Person)
	if errors.Is(err, pgx.ErrNoRows) {
		return actor, ErrDenied
	}
	return actor, err
}

func (s Store) Workspace(ctx context.Context, token string) (Workspace, error) {
	out := Workspace{Tenants: []Tenant{}, Projects: []Project{}}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var who string
		err := tx.QueryRow(ctx, `SELECT i.id::text,i.email,coalesce(m.tenant_id::text,''),coalesce(a.project_id::text,'')
   FROM sessions s JOIN identities i ON i.id=s.person_id LEFT JOIN memberships m USING(person_id,tenant_id)
   LEFT JOIN project_access a ON (a.tenant_id,a.project_id,a.person_id)=(m.tenant_id,s.project_id,s.person_id)
   WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp()`, Digest(token)).Scan(&who, &out.Email, &out.TenantID, &out.ProjectID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSession
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT t.id::text,t.name FROM memberships m JOIN tenants t ON t.id=m.tenant_id WHERE m.person_id=$1 ORDER BY t.name,t.id", who)
		if err != nil {
			return err
		}
		out.Tenants, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Tenant])
		if err != nil {
			return err
		}
		if out.TenantID == "" {
			return nil
		}
		rows, err = tx.Query(ctx, `SELECT a.project_id::text,a.name,a.role,a.can_write,coalesce(ph.name,'')
   FROM project_access a JOIN projects p ON (p.tenant_id,p.id)=(a.tenant_id,a.project_id)
   LEFT JOIN organization_phases ph ON (ph.tenant_id,ph.id)=(p.tenant_id,p.phase)
   WHERE a.tenant_id=$1 AND a.person_id=$2 ORDER BY a.name,a.project_id`, out.TenantID, who)
		if err != nil {
			return err
		}
		out.Projects, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Project])
		return err
	})
	return out, err
}

func (s Store) Select(ctx context.Context, token, tenant string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE sessions s SET tenant_id=m.tenant_id,project_id=NULL FROM memberships m WHERE s.token_hash=$1
 AND s.expires_at>now() AND m.person_id=s.person_id AND m.tenant_id::text=$2`, Digest(token), tenant)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrDenied
	}
	return err
}

func (s Store) Invite(ctx context.Context, token, project, rawEmail, role string) (string, string, error) {
	email, err := emailAddress(rawEmail)
	if err != nil || (role != "editor" && role != "reader") {
		return "", "", ErrInput
	}
	secret := rand.Text()
	var id string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		actor, err := Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if actor.Role != "owner" || !actor.CanWrite {
			return ErrDenied
		}
		var recipients []string
		if err := tx.QueryRow(ctx, "SELECT ARRAY(SELECT id::text FROM identities WHERE email=$1 LIMIT 2)", email).Scan(&recipients); err != nil {
			return err
		}
		if len(recipients) > 1 {
			return ErrInput
		}
		var recipient *string
		if len(recipients) == 1 {
			recipient = &recipients[0]
		}
		return tx.QueryRow(ctx, `INSERT INTO invitations(token_hash,tenant_id,project_id,creator_id,email,role,recipient_id,expires_at)
   VALUES($1,$2,$3,$4,$5,$6,$7,now()+interval '48 hours') RETURNING id::text`, Digest(secret), actor.Tenant, project, actor.Person, email, role, recipient).Scan(&id)
	})
	return secret, id, err
}
func (s Store) RevokeInvitation(ctx context.Context, token, project, id string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		actor, err := Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if actor.Role != "owner" || !actor.CanWrite {
			return ErrDenied
		}
		tag, err := tx.Exec(ctx, "UPDATE invitations SET revoked_at=now() WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND accepted_by IS NULL", actor.Tenant, project, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrDenied
		}
		return err
	})
}
