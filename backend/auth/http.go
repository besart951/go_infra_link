package auth

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"mime"
	"net/http"

	"github.com/besart951/go_infra_link/backend/access"
)

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func seatLimit(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "P0001" && pe.Message == "seat_limit"
}
func Failure(w http.ResponseWriter, err error) {
	code, status := "unavailable", 503
	switch {
	case seatLimit(err):
		code, status = "seat_limit", 409
	case errors.Is(err, access.ErrInput):
		code, status = "invalid_input", 422
	case errors.Is(err, access.ErrDenied):
		code, status = "access_denied", 403
	case errors.Is(err, access.ErrSession):
		code, status = "session_required", 401
	case errors.Is(err, access.ErrInvite):
		code, status = "invitation_invalid", 403
	}
	JSON(w, status, map[string]string{"code": code})
}
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return access.ErrInput
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return access.ErrInput
	}
	return nil
}
func (a *App) Mutation(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != a.config.Origin {
			Failure(w, access.ErrDenied)
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			JSON(w, 415, map[string]string{"code": "json_required"})
			return
		}
		next(w, r)
	}
}

func (a *App) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/invite-login", a.Mutation(a.login))
	mux.HandleFunc("GET /api/auth/callback", a.callback)
	mux.HandleFunc("POST /api/auth/logout", a.Mutation(func(w http.ResponseWriter, r *http.Request) {
		_, err := a.store.Pool.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", access.Digest(a.Session(r)))
		if err != nil {
			Failure(w, err)
			return
		}
		a.cookie(w, "session", "", -1)
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/workspace", func(w http.ResponseWriter, r *http.Request) {
		ws, err := a.store.Workspace(r.Context(), a.Session(r))
		if err != nil {
			Failure(w, err)
			return
		}
		JSON(w, 200, ws)
	})
	mux.HandleFunc("POST /api/workspace/select", a.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TenantID string `json:"tenantId"`
		}
		if err := Decode(w, r, &req); err != nil {
			Failure(w, err)
			return
		}
		if err := a.store.Select(r.Context(), a.Session(r), req.TenantID); err != nil {
			Failure(w, err)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/projects/{id}/members", func(w http.ResponseWriter, r *http.Request) {
		members, err := a.store.Members(r.Context(), a.Session(r), r.PathValue("id"))
		if err != nil {
			Failure(w, err)
			return
		}
		JSON(w, 200, members)
	})
	mux.HandleFunc("POST /api/projects/{id}/members/{person}", a.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var change access.MemberChange
		if err := Decode(w, r, &change); err != nil {
			Failure(w, err)
			return
		}
		if err := a.store.ChangeMember(r.Context(), a.Session(r), r.PathValue("id"), r.PathValue("person"), change); err != nil {
			Failure(w, err)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /api/projects/{id}/invitations", a.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		}
		if err := Decode(w, r, &req); err != nil {
			Failure(w, err)
			return
		}
		secret, id, err := a.store.Invite(r.Context(), a.Session(r), r.PathValue("id"), req.Email, req.Role)
		if err != nil {
			Failure(w, err)
			return
		}
		JSON(w, 201, map[string]string{"url": a.config.Origin + "/workspace#invite=" + secret, "id": id})
	}))
	mux.HandleFunc("POST /api/projects/{id}/invitations/{invite}/revoke", a.Mutation(func(w http.ResponseWriter, r *http.Request) {
		if err := a.store.RevokeInvitation(r.Context(), a.Session(r), r.PathValue("id"), r.PathValue("invite")); err != nil {
			Failure(w, err)
			return
		}
		w.WriteHeader(204)
	}))
}
