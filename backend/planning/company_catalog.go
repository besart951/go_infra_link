package planning

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5"
)

// CompanyCatalog is the company master data shown without a project.
type CompanyCatalog struct {
	CanManage bool    `json:"canManage"`
	Catalog   []Entry `json:"catalog"`
}

// CatalogHistoryEntry is one acknowledged change of a catalogue entry.
type CatalogHistoryEntry struct {
	ID        string          `json:"id"`
	EntityID  string          `json:"entityId"`
	Operation string          `json:"operation"`
	Revision  int64           `json:"revision"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	Actor     string          `json:"actor"`
	At        time.Time       `json:"occurredAt"`
}

const catalogHistoryLimit = 200

func (s Store) CompanyCatalog(ctx context.Context, token, tenant string) (CompanyCatalog, error) {
	var out CompanyCatalog
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		if out.CanManage, err = manager(ctx, tx, a); err != nil {
			return err
		}
		out.Catalog, err = collect[Entry](ctx, tx, "SELECT "+catFields+" FROM planning_catalog WHERE tenant_id=$1 ORDER BY kind,name,id", a.Tenant)
		return err
	})
	return out, err
}

// CatalogHistory lists the latest changes of one entry, newest first.
func (s Store) CatalogHistory(ctx context.Context, token, tenant, entity string) ([]CatalogHistoryEntry, error) {
	var out []CatalogHistoryEntry
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		out, err = collect[CatalogHistoryEntry](ctx, tx, `SELECT h.id::text,h.entity_id::text,h.operation,h.revision,
  coalesce(h.before_state,'null'),coalesce(h.after_state,'null'),i.email,h.occurred_at
  FROM catalog_history h JOIN identities i ON i.id=h.actor_id
  WHERE h.tenant_id=$1 AND h.entity_id::text=$2 ORDER BY h.occurred_at DESC,h.id LIMIT $3`, a.Tenant, entity, catalogHistoryLimit)
		return err
	})
	if out == nil {
		out = []CatalogHistoryEntry{}
	}
	return out, err
}

// CompanyCatalogChange applies a catalogue command for the company. Only
// company administrators change master data.
func (s Store) CompanyCatalogChange(ctx context.Context, token, tenant string, c Change) (Result, error) {
	var out Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		if err = lockStructure(ctx, tx, a.Tenant); err != nil {
			return err
		}
		out, err = companyIdempotent(ctx, tx, a, c.Operation, c, func() (Result, error) {
			var result Result
			var err error
			switch c.Action {
			case "catalog.create", "catalog.update", "catalog.delete":
				result, err = catalogChange(ctx, tx, a, c)
			case "catalog.restore":
				result, err = restoreCatalog(ctx, tx, a, c)
			default:
				return Result{}, access.ErrInput
			}
			if err == nil {
				err = invalidateCompanyEditors(ctx, tx, a.Tenant)
			}
			return result, err
		})
		return err
	})
	return out, notFound(err)
}

func companyIdempotent(ctx context.Context, tx pgx.Tx, a access.Actor, operation string, command any, perform func() (Result, error)) (Result, error) {
	var out Result
	if len(operation) < 16 || len(operation) > 64 {
		return out, access.ErrInput
	}
	raw, err := json.Marshal(command)
	if err != nil {
		return out, err
	}
	var same bool
	err = tx.QueryRow(ctx, "SELECT command=$4::jsonb,result FROM catalog_commands WHERE tenant_id=$1 AND actor_id=$2 AND operation_id=$3", a.Tenant, a.Person, operation, raw).Scan(&same, &out)
	if err == nil {
		if !same {
			return Result{}, ErrConflict
		}
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if out, err = perform(); err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO catalog_commands VALUES($1,$2,$3,$4,$5)", a.Tenant, a.Person, operation, raw, out)
	return out, err
}

// restoreCatalog writes the state recorded by a history entry as a new
// revision. The usual validation still guards references and alarm schemas.
func restoreCatalog(ctx context.Context, tx pgx.Tx, a access.Actor, c Change) (Result, error) {
	var state Entry
	err := tx.QueryRow(ctx, "SELECT after_state FROM catalog_history WHERE tenant_id=$1 AND id::text=$2 AND entity_id::text=$3 AND after_state IS NOT NULL", a.Tenant, c.Entry, c.ID).Scan(&state)
	if err != nil {
		return Result{}, notFound(err)
	}
	metadata := state.Metadata
	return catalogChange(ctx, tx, a, Change{
		Operation: c.Operation, Action: "catalog.update", ID: c.ID, Kind: state.Kind, Name: state.Name, Parent: state.Parent,
		Notification: state.Notification, Revision: c.Revision, Code: state.Code, NumberMin: state.NumberMin, NumberMax: state.NumberMax,
		Metadata: &metadata,
	})
}

// Open editors reload their catalogue choices after a company catalogue change.
func invalidateCompanyEditors(ctx context.Context, tx pgx.Tx, tenant string) error {
	_, err := tx.Exec(ctx, "SELECT invalidate_editor_stream(tenant_id,project_id) FROM project_streams WHERE tenant_id=$1", tenant)
	return err
}

// CompanyRoutes serve company master data. The tenant query parameter names
// the company the browser shows.
func (s Store) CompanyRoutes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.companyCatalogForBrowser(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"))
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, value)
	})
	mux.HandleFunc("GET /api/catalog/{entry}/history", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.CatalogHistory(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"), r.PathValue("entry"))
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, value)
	})
	mux.HandleFunc("POST /api/catalog", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req Change
		if err := auth.Decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		result, err := s.CompanyCatalogChange(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"), req)
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, result)
	}))
}
