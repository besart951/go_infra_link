package jobs

import (
	"encoding/json"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"io"
	"net/http"
)

func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/projects/{id}/jobs", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.State(r.Context(), identity.Session(r), r.PathValue("id"))
		if err != nil {
			auth.Failure(w, err)
			return
		}
		auth.JSON(w, 200, out)
	})
	mux.HandleFunc("POST /api/projects/{id}/jobs", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20))
		dec.DisallowUnknownFields()
		var req Request
		if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
			auth.Failure(w, access.ErrInput)
			return
		}
		id, err := s.Admit(r.Context(), identity.Session(r), r.PathValue("id"), req)
		if err != nil {
			auth.Failure(w, err)
			return
		}
		auth.JSON(w, 202, map[string]string{"id": id})
	}))
	mux.HandleFunc("POST /api/projects/{id}/imports/preview", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20))
		dec.DisallowUnknownFields()
		var req struct {
			File []byte `json:"workbook"`
		}
		if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
			auth.Failure(w, access.ErrInput)
			return
		}
		out, err := s.PreviewImport(r.Context(), identity.Session(r), r.PathValue("id"), req.File)
		if err != nil {
			auth.Failure(w, err)
			return
		}
		auth.JSON(w, 200, out)
	}))
	mux.HandleFunc("GET /api/projects/{id}/jobs/{job}/download", func(w http.ResponseWriter, r *http.Request) {
		kind, data, err := s.Download(r.Context(), identity.Session(r), r.PathValue("id"), r.PathValue("job"))
		if err != nil {
			auth.Failure(w, err)
			return
		}
		mime, name := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "InfraLink.xlsx"
		if kind == "handoff" {
			mime, name = "text/tab-separated-values; charset=utf-8", "Projektabgabe.tsv"
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Content-Disposition", "attachment; filename="+name)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data)
	})
}
func targetError(err error) error {
	if errors.Is(err, access.ErrInput) {
		return Detail{Code: "invalid_target"}
	}
	return err
}
