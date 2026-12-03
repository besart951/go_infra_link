package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
)

func failure(w http.ResponseWriter, err error) {
	var conflict Conflict
	var invalid Invalid
	var alarmField AlarmFieldError
	var batch BatchError
	_ = errors.As(err, &batch)
	switch {
	case errors.As(err, &conflict):
		auth.JSON(w, 409, map[string]any{"code": "conflict", "row": conflict.Current, "rowId": batch.ID})
	case errors.As(err, &alarmField):
		auth.JSON(w, 422, map[string]string{"code": "invalid_value", "field": "alarm", "alarmFieldId": alarmField.ID, "rowId": batch.ID})
	case errors.As(err, &invalid):
		auth.JSON(w, 422, map[string]string{"code": "invalid_value", "field": invalid.Field, "reason": invalid.Reason, "rowId": batch.ID})
	case errors.Is(err, ErrOperation):
		auth.JSON(w, 409, map[string]string{"code": "operation_reused"})
	default:
		auth.Failure(w, err)
	}
}
func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	s.readEditorRoutes(mux, identity)
	s.freeNumberRoutes(mux, identity)
	mux.HandleFunc("GET /api/projects/{id}/snapshot", func(w http.ResponseWriter, r *http.Request) {
		result, err := s.Snapshot(r.Context(), identity.Session(r), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, result)
	})
	mux.HandleFunc("POST /api/projects/{id}/rows", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req NewRow
		if err := auth.Decode(w, r, &req); err != nil {
			failure(w, err)
			return
		}
		c, err := s.Create(r.Context(), identity.Session(r), r.PathValue("id"), req)
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 201, c)
	}))
	mux.HandleFunc("POST /api/projects/{id}/edits", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var e Edit
		if err := auth.Decode(w, r, &e); err != nil {
			failure(w, err)
			return
		}
		result, err := s.Save(r.Context(), identity.Session(r), r.PathValue("id"), e)
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, result)
	}))
	mux.HandleFunc("POST /api/projects/{id}/edits/batch", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
		decoder.DisallowUnknownFields()
		var batch Batch
		if decoder.Decode(&batch) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			failure(w, access.ErrInput)
			return
		}
		result, err := s.SaveBatch(r.Context(), identity.Session(r), r.PathValue("id"), batch)
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, result)
	}))
	mux.HandleFunc("GET /api/projects/{id}/editor-templates/{template}", func(w http.ResponseWriter, r *http.Request) {
		result, err := s.templateBody(r.Context(), identity.Session(r), r.PathValue("id"), r.PathValue("template"), r.URL.Query().Get("version"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, result)
	})
	mux.HandleFunc("POST /api/projects/{id}/presence", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Location string `json:"location"`
		}
		if err := auth.Decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		if err := s.Locate(r.Context(), identity.Session(r), r.PathValue("id"), in.Location); err != nil {
			failure(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/projects/{id}/presence/beat", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Section string `json:"section"`
		}
		if err := auth.Decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		people, cursor, err := s.Beat(r.Context(), identity.Session(r), r.PathValue("id"), in.Section)
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, map[string]any{"people": people, "cursor": cursor})
	}))
	mux.HandleFunc("GET /api/projects/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		s.events(w, r, identity.Session(r), r.PathValue("id"))
	})
}
func send(w http.ResponseWriter, kind string, data any, cursor *int64) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	rc := http.NewResponseController(w)
	if err = rc.SetWriteDeadline(time.Now().Add(time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	defer rc.SetWriteDeadline(time.Time{})
	id := ""
	if cursor != nil {
		id = fmt.Sprintf("id: %d\n", *cursor)
	}
	if _, err = fmt.Fprintf(w, "%sevent: %s\ndata: %s\n\n", id, kind, payload); err != nil {
		return err
	}
	return rc.Flush()
}

// Hold a short permission lock across one bounded flush. A revocation can
// commit between frames and prevents transmission of the remaining backlog.
func (s Store) deliver(ctx context.Context, token, project string, write func(access.Actor) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		return write(a)
	})
}
func (s Store) events(w http.ResponseWriter, r *http.Request, token, project string) {
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		raw = r.URL.Query().Get("after")
	}
	after, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || after < 0 {
		failure(w, access.ErrInput)
		return
	}
	connection := ""
	defer func() { s.leave(connection) }()
	var started bool
	tick := time.NewTicker(650 * time.Millisecond)
	defer tick.Stop()
	var previousPeople string
	var previousWrite bool
	heartbeat := time.Time{}
	for {
		state, err := s.poll(r.Context(), token, project, after, &connection)
		if err != nil {
			if !started {
				failure(w, err)
			} else if revoked(err) {
				_ = send(w, "revoked", struct{}{}, nil)
			}
			return
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			started = true
		}
		if state.Reset {
			_ = send(w, "reset", struct{}{}, nil)
			return
		}
		for _, c := range state.Changes {
			if err = s.deliverChange(r.Context(), token, project, c, func() error { return send(w, "change", c, &c.Cursor) }); err != nil {
				if errors.Is(err, errDetached) {
					_ = send(w, "reset", struct{}{}, nil)
				} else if revoked(err) {
					_ = send(w, "revoked", struct{}{}, nil)
				}
				return
			}
			after = c.Cursor
		}
		if state.key() != previousPeople || state.CanWrite != previousWrite || time.Since(heartbeat) >= 5*time.Second {
			if err = s.deliver(r.Context(), token, project, func(a access.Actor) error {
				return send(w, "presence", map[string]any{"count": len(state.People), "people": state.People, "canWrite": a.CanWrite}, nil)
			}); err != nil {
				if revoked(err) {
					_ = send(w, "revoked", struct{}{}, nil)
				}
				return
			}
			previousPeople, previousWrite, heartbeat = state.key(), state.CanWrite, time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}
