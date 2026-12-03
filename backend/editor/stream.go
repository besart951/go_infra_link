package editor

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

const batchLimit = 64

type delivery struct {
	Changes         []Change
	People          []Person
	CanWrite, Reset bool
}

// Person is someone with a live connection to the project.
type Person struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Location string `json:"location"`
	// Device names the device for a device location.
	Device string `json:"device,omitempty"`
}

// key changes whenever someone joins, leaves or moves.
func (d delivery) key() string {
	var b strings.Builder
	for _, p := range d.People {
		b.WriteString(p.ID + "@" + p.Location + ";")
	}
	return b.String()
}

// Each read is authorized from the database. Presence is a short lease and is
// counted per person, including only sessions which still see this project.
func (s Store) poll(ctx context.Context, token, project string, after int64, connection *string) (delivery, error) {
	var out delivery
	var nextConnection string
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		out.CanWrite = a.CanWrite
		var high int64
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, project).Scan(&high); err != nil {
			return err
		}
		if after < 0 || after > high || high-after > batchLimit {
			out.Reset = true
			return nil
		}
		rows, err := tx.Query(ctx, "SELECT row_after,cursor FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND cursor>$3 ORDER BY cursor LIMIT $4", a.Tenant, project, after, batchLimit)
		if err != nil {
			return err
		}
		out.Changes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change])
		if err != nil {
			return err
		}
		if int64(len(out.Changes)) != high-after {
			out.Reset = true
			return nil
		}
		if *connection == "" {
			if _, err = tx.Exec(ctx, "DELETE FROM editor_presence WHERE expires_at<now()"); err != nil {
				return err
			}
			err = tx.QueryRow(ctx, "INSERT INTO editor_presence(tenant_id,project_id,session_hash,expires_at,delivered_cursor) VALUES($1,$2,$3,now()+interval '15 seconds',$4) RETURNING connection_id::text", a.Tenant, project, access.Digest(token), after).Scan(&nextConnection)
		} else {
			_, err = tx.Exec(ctx, "UPDATE editor_presence SET expires_at=now()+interval '15 seconds',delivered_cursor=$2 WHERE connection_id=$1 AND (expires_at<now()+interval '8 seconds' OR delivered_cursor<$2)", *connection, after)
		}
		if err != nil {
			return err
		}
		out.People, err = present(ctx, tx, a.Tenant, project)
		return err
	})
	if err == nil && nextConnection != "" {
		*connection = nextConnection
	}
	return out, err
}

// present lists one entry per person with the location of their most
// recently renewed connection. Only sessions that still see the project count.
func present(ctx context.Context, tx pgx.Tx, tenant, project string) ([]Person, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (i.id) i.id::text,i.email,coalesce(e.location,''),
     coalesce(device_designation(r.tenant_id,r.id),r.fields->>'designation',r.fields->>'name','')
   FROM editor_presence e
   JOIN sessions s ON s.token_hash=e.session_hash AND s.tenant_id=e.tenant_id
   JOIN project_access a ON (a.tenant_id,a.project_id,a.person_id)=(e.tenant_id,e.project_id,s.person_id)
   JOIN identities i ON i.id=s.person_id
   LEFT JOIN project_editor_rows r ON e.location LIKE 'device:%' AND r.tenant_id=e.tenant_id AND r.project_id=e.project_id AND r.id::text=substr(e.location,8)
   WHERE e.tenant_id=$1 AND e.project_id=$2 AND e.expires_at>now() AND s.expires_at>now()
   ORDER BY i.id,e.location LIKE 'tab:%',e.expires_at DESC LIMIT 200`, tenant, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
}

// Beat keeps a project tab without live stream present for 20 seconds and
// returns who is in the project and the stream cursor, so the tab can reload
// after changes made elsewhere.
func (s Store) Beat(ctx context.Context, token, project, section string) ([]Person, int64, error) {
	if !sections.MatchString(section) {
		return nil, 0, access.ErrInput
	}
	var out []Person
	var cursor int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		key := access.Digest(token)
		// Only this session's own tab rows; expired stream rows are left to poll, which re-creates them.
		if _, err = tx.Exec(ctx, "DELETE FROM editor_presence WHERE tenant_id=$1 AND project_id=$2 AND session_hash=$3 AND location LIKE 'tab:%'", a.Tenant, project, key); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO editor_presence(tenant_id,project_id,session_hash,expires_at,location) VALUES($1,$2,$3,now()+interval '20 seconds',$4)", a.Tenant, project, key, "tab:"+section); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, project).Scan(&cursor); err != nil {
			return err
		}
		out, err = present(ctx, tx, a.Tenant, project)
		return err
	})
	return out, cursor, err
}

var (
	locations = regexp.MustCompile(`^(device:[0-9a-f-]{36})?$`)
	sections  = regexp.MustCompile(`^(structure|templates|participants|excel|history|settings)$`)
)

// Locate records where this session works in the project. It changes only
// the caller's own connections and needs current project access.
func (s Store) Locate(ctx context.Context, token, project, location string) error {
	if !locations.MatchString(location) {
		return access.ErrInput
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE editor_presence SET location=nullif($4,'') WHERE tenant_id=$1 AND project_id=$2 AND session_hash=$3 AND (location IS NULL OR location LIKE 'device:%')", a.Tenant, project, access.Digest(token), location)
		return err
	})
}

func (s Store) leave(id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = s.Pool.Exec(ctx, "DELETE FROM editor_presence WHERE connection_id=$1", id)
}
func revoked(err error) bool {
	return errors.Is(err, access.ErrDenied) || errors.Is(err, access.ErrSession)
}
