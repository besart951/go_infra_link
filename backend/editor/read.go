package editor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5"
)

const editorPageSize = 100
const editorRetainLimit = 40

type rowPage struct {
	Snapshot
	Total      int    `json:"total"`
	References []Row  `json:"references,omitempty"`
	DraftScope string `json:"draftScope,omitempty"`
}

// sortable device columns; each sort ends with the row ID for stable pages.
var sortable = map[string]string{
	"designation": "coalesce(device_designation(r.tenant_id,r.id),r.fields->>'designation')",
	"name":        "r.fields->>'name'", "bmk": "r.fields->>'bmk'", "description": "r.fields->>'description'",
	"number": "lpad(r.fields->>'number',2,'0')",
}

func orderClause(sort string) (string, bool) {
	if sort == "" {
		return "r.id", true
	}
	direction := "ASC"
	if strings.HasPrefix(sort, "-") {
		sort, direction = sort[1:], "DESC"
	}
	expr, ok := sortable[sort]
	if !ok {
		return "", false
	}
	return "lower(" + expr + ") " + direction + " NULLS LAST,r.id", true
}

func (s Store) readDevicePage(ctx context.Context, token, project, device, system, query, sort string, offset int, full bool) (rowPage, error) {
	out := rowPage{}
	order, ok := orderClause(sort)
	if !ok || (device != "" && sort != "") {
		return out, access.ErrInput
	}
	if (device != "" && !uuidText(device)) || (system != "" && system != "unassigned" && !uuidText(system)) ||
		!textField(query, 0, 250) || offset < 0 || offset > 2147483647 {
		return out, access.ErrInput
	}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		out.CanWrite = a.CanWrite
		if device == "" {
			scope := sha256.Sum256([]byte(a.Person + "/" + a.Tenant + "/" + a.Project))
			out.DraftScope = hex.EncodeToString(scope[:])
		}
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, a.Project).Scan(&out.Cursor); err != nil {
			return err
		}
		if device != "" {
			if _, err = StorageProject(ctx, tx, a.Tenant, a.Project, device); err != nil {
				return err
			}
		}
		const matches = `
            FROM project_editor_rows r
            LEFT JOIN project_device_assignments a ON a.tenant_id=r.tenant_id AND a.project_id=r.project_id AND a.device_id=coalesce(r.parent_id,r.id)
            WHERE r.tenant_id=$1 AND r.project_id=$2
              AND (($3='' AND r.kind='device') OR ($3<>'' AND r.kind='bacnet' AND r.parent_id::text=$3))
              AND ($4='' OR ($4='unassigned' AND a.system_id IS NULL) OR a.system_id::text=$4)
              AND ($5='' OR EXISTS (
                  SELECT 1 FROM jsonb_each_text(r.fields) v WHERE strpos(lower(v.value),lower($5))>0
              ) OR (r.kind='device' AND strpos(lower(coalesce(device_designation(r.tenant_id,r.id),'')),lower($5))>0) OR (r.kind='device' AND EXISTS (
                  SELECT 1 FROM project_editor_rows child, jsonb_each_text(child.fields) v
                  WHERE child.tenant_id=r.tenant_id AND child.project_id=r.project_id AND child.parent_id=r.id
                    AND strpos(lower(v.value),lower($5))>0
              )))`
		args := []any{a.Tenant, a.Project, device, system, query}
		if err = tx.QueryRow(ctx, "SELECT count(*)"+matches, args...).Scan(&out.Total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT r.id::text,r.kind,coalesce(r.parent_id::text,''),r.revision,
            CASE WHEN $8::boolean OR r.kind='bacnet' THEN r.fields
                 ELSE jsonb_build_object('designation',r.fields->>'designation','name',r.fields->>'name') END`+
			matches+" ORDER BY "+order+" OFFSET $6 LIMIT $7", append(args, offset, editorPageSize, full)...)
		if err != nil {
			return err
		}
		out.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Row])
		if out.Rows == nil {
			out.Rows = []Row{}
		}
		if err != nil || device == "" {
			return err
		}
		refs := []string{}
		for _, row := range out.Rows {
			if link := row.Values["softwareReferenceId"]; link != "" {
				refs = append(refs, link)
			}
		}
		if len(refs) == 0 {
			return nil
		}
		referenceRows, err := tx.Query(ctx, `SELECT id::text,kind,parent_id::text,revision,
             jsonb_build_object('fixedText',fields->>'fixedText','softwareType',fields->>'softwareType','softwareNumber',fields->>'softwareNumber')
             FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND parent_id::text=$3 AND id::text=ANY($4)`, a.Tenant, a.Project, device, refs)
		if err != nil {
			return err
		}
		out.References, err = pgx.CollectRows(referenceRows, pgx.RowToStructByPos[Row])
		return err
	})
	return out, err
}

func (s Store) retainRows(ctx context.Context, token, project string, ids []string) ([]Row, error) {
	if len(ids) < 1 || len(ids) > editorRetainLimit {
		return nil, access.ErrInput
	}
	for _, id := range ids {
		if !uuidText(id) {
			return nil, access.ErrInput
		}
	}
	result := []Row{}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+rowColumns+` FROM project_editor_rows
        WHERE tenant_id=$1 AND project_id=$2 AND (id::text=ANY($3) OR id IN (
            SELECT parent_id FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=ANY($3)))`, a.Tenant, a.Project, ids)
		if err != nil {
			return err
		}
		result, err = pgx.AppendRows(result, rows, pgx.RowToStructByPos[Row])
		return err
	})
	return result, err
}

func (s Store) readEditorRoutes(mux *http.ServeMux, identity *auth.App) {
	load := func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		offset := 0
		var err error
		if raw := values.Get("offset"); raw != "" {
			offset, err = strconv.Atoi(raw)
		}
		if err != nil {
			failure(w, access.ErrInput)
			return
		}
		out, err := s.readDevicePage(r.Context(), identity.Session(r), r.PathValue("id"), r.PathValue("device"),
			values.Get("system"), strings.TrimSpace(values.Get("q")), values.Get("sort"), offset, values.Get("fields") == "full")
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, out)
	}
	mux.HandleFunc("GET /api/projects/{id}/editor/devices", load)
	mux.HandleFunc("GET /api/projects/{id}/editor/devices/{device}/bacnet", load)
	mux.HandleFunc("GET /api/projects/{id}/editor/drafts", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.retainRows(r.Context(), identity.Session(r), r.PathValue("id"), r.URL.Query()["id"])
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, out)
	})
}
