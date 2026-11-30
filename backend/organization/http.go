package organization

import (
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
)

type invalidField string

func (f invalidField) Error() string { return "invalid_value" }
func (f invalidField) Unwrap() error { return access.ErrInput }
func failure(w http.ResponseWriter, err error) {
	var pe *pgconn.PgError
	var field invalidField
	switch {
	case errors.As(err, &field):
		auth.JSON(w, 422, map[string]string{"code": "invalid_value", "field": string(field)})
	case errors.As(err, &pe) && pe.Code == "23505" && (pe.ConstraintName == "org_roles_tenant_id_name_key" || pe.ConstraintName == "org_teams_tenant_id_name_key" || pe.ConstraintName == "org_phases_tenant_id_name_key"):
		auth.JSON(w, 422, map[string]string{"code": "name_in_use", "field": "name"})
	case errors.Is(err, errLastOwner):
		auth.JSON(w, 422, map[string]string{"code": "last_owner"})
	case errors.Is(err, errInUse), errors.Is(err, errConflict):
		auth.JSON(w, 409, map[string]string{"code": err.Error()})
	case errors.As(err, &pe) && (pe.Code == "23505" || pe.Code == "22P02" || pe.Code == "23503"):
		auth.Failure(w, access.ErrInput)
	default:
		auth.Failure(w, err)
	}
}
func (s Store) Routes(m *http.ServeMux, identity *auth.App) {
	m.HandleFunc("GET /api/organization", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		state, err := s.State(r.Context(), identity.Session(r), query.Get("tenant"), query.Get("project"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, state)
	})
	m.HandleFunc("POST /api/organization", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var c Command
		if err := auth.Decode(w, r, &c); err != nil {
			failure(w, err)
			return
		}
		query := r.URL.Query()
		seats, err := s.Change(r.Context(), identity.Session(r), query.Get("tenant"), query.Get("project"), c)
		if err != nil {
			failure(w, err)
			return
		}
		if seats != nil {
			auth.JSON(w, 200, seats)
			return
		}
		w.WriteHeader(204)
	}))
}
