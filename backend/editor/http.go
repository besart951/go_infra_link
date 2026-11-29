package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
)

func failure(w http.ResponseWriter, err error) {
	var conflict Conflict
	var invalid Invalid
	switch {
	case errors.As(err, &conflict):
		auth.JSON(w, 409, map[string]any{"code": "conflict", "row": conflict.Current})
	case errors.As(err, &invalid):
		auth.JSON(w, 422, map[string]string{"code": "invalid_value", "field": invalid.Field})
	case errors.Is(err, ErrOperation):
		auth.JSON(w, 409, map[string]string{"code": "operation_reused"})
	default:
		auth.Failure(w, err)
	}
}
func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/projects/{id}/snapshot", func(w http.ResponseWriter, r *http.Request) {
		result, err := s.Snapshot(r.Context(), identity.Session(r), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, 200, result)
	})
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
	if err = rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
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
	var previousCount int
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
			if err = send(w, "change", c, &c.Cursor); err != nil {
				return
			}
			after = c.Cursor
		}
		if state.Count != previousCount || state.CanWrite != previousWrite || time.Since(heartbeat) >= 5*time.Second {
			if err = send(w, "presence", map[string]any{"count": state.Count, "canWrite": state.CanWrite}, nil); err != nil {
				return
			}
			previousCount, previousWrite, heartbeat = state.Count, state.CanWrite, time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}
