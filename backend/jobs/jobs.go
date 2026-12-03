// Package jobs runs project-scoped, durable work and publishes guarded artifacts.
package jobs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/planning"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"time"
)

type Store struct{ Pool *pgxpool.Pool }
type Request struct {
	Kind      string `json:"kind"`
	Operation string `json:"operationId"`
	File      []byte `json:"workbook,omitempty"`
	Target    string `json:"targetProjectId,omitempty"`
	Node      string `json:"nodeId,omitempty"`
	Parent    string `json:"parentId,omitempty"`
	// Nodes limits an export to the devices below these buildings or cabinets.
	Nodes []string `json:"nodeIds,omitempty"`
}
type Detail struct {
	Code  string `json:"code,omitempty"`
	Row   int    `json:"row,omitempty"`
	Field string `json:"field,omitempty"`
}

func (e Detail) Error() string { return e.Code }

type Entry struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Status  string    `json:"status"`
	Detail  Detail    `json:"detail"`
	Created time.Time `json:"createdAt"`
}
type Notification struct {
	Job  string    `json:"jobId"`
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}
type State struct {
	Jobs          []Entry        `json:"jobs"`
	Notifications []Notification `json:"notifications"`
}

func permit(ctx context.Context, tx pgx.Tx, key []byte, project string, req Request) (access.Actor, error) {
	a, err := access.ScopeHash(ctx, tx, key, project)
	if err != nil {
		return a, err
	}
	switch req.Kind {
	case "export":
		if err = checkNodes(ctx, tx, a, req.Nodes); err != nil {
			return a, err
		}
	case "handoff":
	case "import":
		if !a.CanWrite {
			return a, access.ErrDenied
		}
	case "copy":
		if !a.CanWrite {
			return a, access.ErrDenied
		}
		dest, err := access.ScopeHash(ctx, tx, key, req.Target)
		if err != nil {
			return a, err
		}
		if !dest.CanWrite || dest.Tenant != a.Tenant {
			return a, access.ErrDenied
		}
	default:
		return a, access.ErrInput
	}
	return a, nil
}
func (s Store) Admit(ctx context.Context, token, project string, req Request) (string, error) {
	if len(req.Operation) < 16 || len(req.Operation) > 64 || len(req.File) > 2<<20 || (req.Kind == "import") != (len(req.File) > 0) {
		return "", access.ErrInput
	}
	var id string
	raw := req.File
	req.File = nil
	digest := sha256.Sum256(raw)
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		key := access.Digest(token)
		a, err := permit(ctx, tx, key, project, req)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO project_jobs(tenant_id,project_id,actor_id,session_hash,operation_id,kind,request,input_hash,input_file)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(tenant_id,project_id,actor_id,operation_id) DO UPDATE SET operation_id=excluded.operation_id
   WHERE project_jobs.request=excluded.request AND project_jobs.input_hash=excluded.input_hash RETURNING id::text`, a.Tenant, project, a.Person, key, req.Operation, req.Kind, req, digest[:], raw).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrInput
		}
		return err
	})
	return id, err
}

// PreviewImport validates a workbook and lists the changed cells. Its
// transaction is always rolled back, so nothing is written.
func (s Store) PreviewImport(ctx context.Context, token, project string, file []byte) (Preview, error) {
	out := Preview{Changes: []CellChange{}}
	if len(file) == 0 || len(file) > 2<<20 {
		return out, access.ErrInput
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	key := access.Digest(token)
	a, err := permit(ctx, tx, key, project, Request{Kind: "import"})
	if err != nil {
		return out, err
	}
	err = importBook(ctx, tx, key, a, "preview:"+rand.Text(), file, &out)
	var detail Detail
	if errors.As(err, &detail) {
		out.Error = &detail
		return out, nil
	}
	return out, err
}

func (s Store) State(ctx context.Context, token, project string) (State, error) {
	var out State
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id::text,kind,status,detail,created_at FROM project_jobs WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 ORDER BY created_at DESC,id", a.Tenant, project, a.Person)
		if err != nil {
			return err
		}
		out.Jobs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT j.id::text,j.kind,n.at FROM job_notifications n JOIN project_jobs j ON n.job_id=j.id WHERE j.tenant_id=$1 AND j.project_id=$2 AND n.recipient=$3 ORDER BY n.at DESC", a.Tenant, project, a.Person)
		if err != nil {
			return err
		}
		out.Notifications, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Notification])
		return err
	})
	return out, err
}
func (s Store) Download(ctx context.Context, token, project, job string) (string, []byte, error) {
	var kind string
	var data []byte
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, "SELECT kind,artifact FROM project_jobs WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND id::text=$4 AND status='completed' AND artifact IS NOT NULL", a.Tenant, project, a.Person, job).Scan(&kind, &data)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrDenied
		}
		return err
	})
	return kind, data, err
}

type claim struct{ ID, Lease string }

func (s Store) claim(ctx context.Context) (claim, error) {
	var c claim
	err := s.Pool.QueryRow(ctx, `WITH exhausted AS (UPDATE project_jobs SET status='failed',finished_at=now(),lease=NULL,lease_until=NULL,detail='{"code":"job_failed"}'
 WHERE status='running' AND lease_until<clock_timestamp() AND attempts>=3),
 candidate AS (SELECT id FROM project_jobs WHERE attempts<3 AND (status='queued' OR (status='running' AND lease_until<clock_timestamp())) ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE project_jobs j SET status='running',lease=gen_random_uuid(),lease_until=clock_timestamp()+interval '2 minutes',attempts=attempts+1 FROM candidate c WHERE j.id=c.id RETURNING j.id::text,j.lease::text`).Scan(&c.ID, &c.Lease)
	return c, err
}
func (s Store) finish(ctx context.Context, c claim) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var tenant, project, person string
		var key, file []byte
		var req Request
		var attempts int
		err := tx.QueryRow(ctx, `SELECT tenant_id::text,project_id::text,actor_id::text,session_hash,request,input_file,attempts FROM project_jobs
    WHERE id=$1 AND lease=$2 AND status='running' AND lease_until>clock_timestamp() FOR UPDATE`, c.ID, c.Lease).Scan(&tenant, &project, &person, &key, &req, &file, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var artifact []byte
		// A savepoint rolls back all partial effects before marking a failed attempt.
		runErr := pgx.BeginFunc(ctx, tx, func(work pgx.Tx) error {
			a, err := permit(ctx, work, key, project, req)
			if err != nil {
				// A removed export area fails the job instead of retrying it.
				return targetError(err)
			}
			if a.Tenant != tenant || a.Person != person {
				return access.ErrDenied
			}
			switch req.Kind {
			case "export":
				artifact, err = exportBook(ctx, work, a, req.Nodes)
			case "import":
				err = importBook(ctx, work, key, a, req.Operation, file)
			case "copy":
				err = targetError(planning.CopyCabinet(ctx, work, key, a.Project, req.Target, req.Node, req.Parent, c.ID))
			case "handoff":
				artifact, err = handoff(ctx, work, a)
			}
			if err != nil {
				return err
			}
			_, err = permit(ctx, work, key, project, req)
			return err
		})
		status := "completed"
		detail := Detail{}
		if runErr != nil {
			artifact = nil
			switch {
			case errors.Is(runErr, access.ErrDenied), errors.Is(runErr, access.ErrSession):
				status = "revoked"
				detail.Code = "access_denied"
			case errors.As(runErr, &detail):
				status = "failed"
			case attempts < 3:
				status = "queued"
			default:
				status = "failed"
				detail.Code = "job_failed"
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE project_jobs SET status=$3,detail=$4,artifact=$5,lease=NULL,lease_until=NULL,finished_at=CASE WHEN $3='queued' THEN NULL ELSE now() END
    WHERE id=$1 AND lease=$2 AND lease_until>clock_timestamp()`, c.ID, c.Lease, status, detail, artifact)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("job lease expired")
		}
		if status == "completed" {
			if _, err = tx.Exec(ctx, "INSERT INTO job_notifications(job_id,recipient) VALUES($1,$2) ON CONFLICT DO NOTHING", c.ID, person); err != nil {
				return err
			}
		}
		if status == "completed" || status == "failed" {
			_, err = tx.Exec(ctx, "INSERT INTO notifications(tenant_id,person_id,project_id,kind,subject) VALUES($1,$2,$3,$4,$5)", tenant, person, project, "job."+status, req.Kind)
		}
		return err
	})
}
func (s Store) Next(ctx context.Context) (bool, error) {
	c, err := s.claim(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.finish(ctx, c)
}
func (s Store) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		worked, err := s.Next(ctx)
		if err != nil && ctx.Err() != nil {
			return nil
		}
		if err != nil {
			slog.Warn("job processing unavailable")
		}
		if err != nil || !worked {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return nil
}
