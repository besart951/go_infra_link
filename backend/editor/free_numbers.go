package editor

import (
	"context"
	"net/http"
	"strconv"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5"
)

const maxDeviceNumber = 99

// FreeNumbers returns up to count unused device numbers from start for one
// SPS system, system part and apparat. Gaps are filled first; the result can
// be shorter when the range is exhausted.
func (s Store) FreeNumbers(ctx context.Context, token, project, system, part, apparat string, start, count int) ([]int, error) {
	if !uuidText(system) || !uuidText(part) || !uuidText(apparat) || start < 1 || start > maxDeviceNumber || count < 1 || count > maxDeviceNumber {
		return nil, access.ErrInput
	}
	free := []int{}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		var visible bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND kind='system')", a.Tenant, a.Project, system).Scan(&visible); err != nil {
			return err
		}
		if !visible {
			return access.ErrDenied
		}
		// The same scope as ValidateApparatNumber: numbers are unique per system, part and apparat.
		rows, err := tx.Query(ctx, `SELECT DISTINCT ltrim(r.fields->>'number','0') FROM device_assignments a JOIN editor_rows r
            ON (r.tenant_id,r.project_id,r.id)=(a.tenant_id,a.project_id,a.device_id)
            WHERE a.tenant_id=$1 AND a.system_id::text=$2 AND r.kind='device'
              AND r.fields->>'systemPartId'=$3 AND r.fields->>'apparatId'=$4 AND coalesce(r.fields->>'number','')<>''`,
			a.Tenant, system, part, apparat)
		if err != nil {
			return err
		}
		used, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		taken := map[int]bool{}
		for _, value := range used {
			if n, err := strconv.Atoi(value); err == nil {
				taken[n] = true
			}
		}
		for n := start; n <= maxDeviceNumber && len(free) < count; n++ {
			if !taken[n] {
				free = append(free, n)
			}
		}
		return nil
	})
	return free, err
}

func (s Store) freeNumberRoutes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/projects/{id}/editor/free-numbers", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, err1 := strconv.Atoi(q.Get("start"))
		count, err2 := strconv.Atoi(q.Get("count"))
		if err1 != nil || err2 != nil {
			failure(w, access.ErrInput)
			return
		}
		free, err := s.FreeNumbers(r.Context(), identity.Session(r), r.PathValue("id"), q.Get("systemId"), q.Get("systemPartId"), q.Get("apparatId"), start, count)
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, map[string][]int{"numbers": free})
	})
}
