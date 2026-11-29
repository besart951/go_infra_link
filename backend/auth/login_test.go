package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginAndCookie(t *testing.T) {
	for raw, ok := range map[string]bool{"https://infralink.example": true, "http://127.0.0.1:5187": true, "http://[::1]:5187": true, "http://example.test": false, "https://user@site.example": false, "https://site.example/path": false, "https://site.example?test=1": false} {
		if validURL(raw, true) != ok {
			t.Fatalf("origin %q", raw)
		}
	}
	app := App{secure: true, config: Config{Origin: "https://infralink.example"}}
	w := httptest.NewRecorder()
	app.cookie(w, "session", "opaque", 120)
	c := w.Result().Cookies()[0]
	if c.Name != "__Host-infralink_session" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("invalid session cookie")
	}
	for _, tc := range []struct {
		origin, media string
		status        int
	}{{"https://unknown.example", "application/json", 403}, {"", "application/json", 403}, {app.config.Origin, "text/plain", 415}, {app.config.Origin, "application/json", 204}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/workspace/select", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.media)
		app.Mutation(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })(w, r)
		if w.Code != tc.status {
			t.Fatalf("unexpected mutation status %d", w.Code)
		}
	}
}
