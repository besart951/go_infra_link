// Package notices keeps personal notifications within the session's company.
package notices

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

// Notice is one notification. ProjectName is set only while the person still
// sees the project, so a former member learns nothing new about it.
type Notice struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Subject     string     `json:"subject"`
	ProjectID   string     `json:"projectId,omitempty"`
	ProjectName string     `json:"projectName,omitempty"`
	Created     time.Time  `json:"createdAt"`
	Read        *time.Time `json:"readAt"`
}

type Inbox struct {
	Unread  int      `json:"unread"`
	Notices []Notice `json:"notices"`
}

const listLimit = 50

func (s Store) Inbox(ctx context.Context, token string) (Inbox, error) {
	out := Inbox{Notices: []Notice{}}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.SessionScope(ctx, tx, token)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE tenant_id=$1 AND person_id=$2 AND read_at IS NULL", a.Tenant, a.Person).Scan(&out.Unread); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT n.id::text,n.kind,n.subject,
     CASE WHEN p.id IS NULL THEN '' ELSE n.project_id::text END,coalesce(p.name,''),n.created_at,n.read_at
   FROM notifications n
   LEFT JOIN project_access a ON (a.tenant_id,a.project_id,a.person_id)=(n.tenant_id,n.project_id,n.person_id)
   LEFT JOIN projects p ON a.project_id IS NOT NULL AND (p.tenant_id,p.id)=(n.tenant_id,n.project_id)
   WHERE n.tenant_id=$1 AND n.person_id=$2 ORDER BY n.created_at DESC,n.id LIMIT $3`, a.Tenant, a.Person, listLimit)
		if err != nil {
			return err
		}
		out.Notices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Notice])
		return err
	})
	return out, err
}

var uuid = regexp.MustCompile(`^[0-9a-f-]{36}$`)

// MarkRead marks the given notifications, or all of them, as read. Unknown
// IDs and other people's notifications are ignored.
func (s Store) MarkRead(ctx context.Context, token string, ids []string, all bool) error {
	if len(ids) > listLimit || all == (len(ids) > 0) {
		return access.ErrInput
	}
	for _, id := range ids {
		if !uuid.MatchString(id) {
			return access.ErrInput
		}
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.SessionScope(ctx, tx, token)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE notifications SET read_at=clock_timestamp()
   WHERE tenant_id=$1 AND person_id=$2 AND read_at IS NULL AND ($3 OR id::text=ANY($4::text[]))`, a.Tenant, a.Person, all, ids)
		return err
	})
}

func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Inbox(r.Context(), identity.Session(r))
		if err != nil {
			auth.Failure(w, err)
			return
		}
		auth.JSON(w, 200, out)
	})
	mux.HandleFunc("POST /api/notifications/read", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
			All bool     `json:"all"`
		}
		if err := auth.Decode(w, r, &in); err != nil {
			auth.Failure(w, err)
			return
		}
		if err := s.MarkRead(r.Context(), identity.Session(r), in.IDs, in.All); err != nil {
			auth.Failure(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
