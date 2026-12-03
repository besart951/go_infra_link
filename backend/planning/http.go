package planning

import (
	"context"
	"errors"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/besart951/go_infra_link/backend/editor"
	"net/http"
)

func fail(w http.ResponseWriter, err error) {
	var used InUse
	var conflict editor.Conflict
	var invalid editor.Invalid
	switch {
	case errors.As(err, &used):
		auth.JSON(w, 409, map[string]any{"code": "in_use", "count": used.Count})
	case errors.As(err, &conflict) || errors.Is(err, ErrConflict) || errors.Is(err, editor.ErrOperation):
		auth.JSON(w, 409, map[string]string{"code": "revision_conflict"})
	case errors.As(err, &invalid):
		auth.JSON(w, 422, map[string]string{"code": "invalid_value", "field": invalid.Field, "reason": invalid.Reason})
	default:
		auth.Failure(w, err)
	}
}
func get[T any](identity *auth.App, reader func(context.Context, string, string) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := reader(r.Context(), identity.Session(r), r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, value)
	}
}
func post[T any](identity *auth.App, write func(context.Context, string, string, T) (Result, error)) http.HandlerFunc {
	return identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req T
		if err := auth.Decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		result, err := write(r.Context(), identity.Session(r), r.PathValue("id"), req)
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, result)
	})
}
func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/projects/{id}/device-links", get(identity, s.DeviceLinks))
	mux.HandleFunc("POST /api/projects/{id}/device-links", post(identity, s.DeviceLink))
	mux.HandleFunc("GET /api/projects/{id}/planning", get(identity, s.stateForBrowser))
	mux.HandleFunc("GET /api/projects/{id}/history", get(identity, s.History))
	mux.HandleFunc("POST /api/projects/{id}/planning", post(identity, s.Change))
	mux.HandleFunc("POST /api/projects/{id}/templates", post(identity, s.Template))
	mux.HandleFunc("POST /api/projects/{id}/restore", post(identity, s.Restore))
}
