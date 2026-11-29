// Package auth adapts OpenID Connect to server-owned, revocable sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type Config struct{ Origin, Issuer, ClientID, ClientSecret string }
type App struct {
	store    access.Store
	config   Config
	client   oauth2.Config
	verifier *oidc.IDTokenVerifier
	secure   bool
}

func validURL(raw string, origin bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (origin && u.Path != "") {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || (u.Scheme == "http" && ip != nil && ip.IsLoopback())
}
func New(ctx context.Context, store access.Store, c Config) (*App, error) {
	if !validURL(c.Origin, true) || !validURL(c.Issuer, false) || c.ClientID == "" || c.ClientSecret == "" {
		return nil, errors.New("invalid OIDC configuration")
	}
	provider, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, errors.New("OIDC discovery unavailable")
	}
	return &App{store: store, config: c, secure: strings.HasPrefix(c.Origin, "https://"),
		client:   oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, RedirectURL: c.Origin + "/api/auth/callback", Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email"}},
		verifier: provider.Verifier(&oidc.Config{ClientID: c.ClientID})}, nil
}

func (a *App) cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (a *App) cookieName(name string) string {
	if a.secure {
		return "__Host-infralink_" + name
	}
	return "infralink_" + name
}
func (a *App) value(r *http.Request, name string) string {
	c, err := r.Cookie(a.cookieName(name))
	if err != nil {
		return ""
	}
	return c.Value
}
func (a *App) Session(r *http.Request) string { return a.value(r, "session") }
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	state, browser, nonce, verifier := rand.Text(), rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	var invite []byte
	if r.Method == http.MethodPost {
		var body struct {
			Invite string `json:"invite"`
		}
		if err := Decode(w, r, &body); err != nil || body.Invite == "" || len(body.Invite) > 256 {
			Failure(w, access.ErrInvite)
			return
		}
		invite = access.Digest(body.Invite)
	}
	_, err := a.store.Pool.Exec(r.Context(), `WITH expired AS (DELETE FROM login_flows WHERE expires_at<=now())
 INSERT INTO login_flows(state_hash,browser_hash,nonce,verifier,invite_hash,expires_at) VALUES($1,$2,$3,$4,$5,now()+interval '10 minutes')`,
		access.Digest(state), access.Digest(browser), nonce, verifier, invite)
	if err != nil {
		Failure(w, err)
		return
	}
	a.cookie(w, "login", browser, 600)
	target := a.client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	if invite != nil {
		JSON(w, 200, map[string]string{"url": target})
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}
func (a *App) callback(w http.ResponseWriter, r *http.Request) {
	browser := a.value(r, "login")
	a.cookie(w, "login", "", -1)
	reject := func() { http.Redirect(w, r, "/workspace?error=login", http.StatusSeeOther) }
	if browser == "" {
		reject()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var nonce, verifier string
	var invite []byte
	err := a.store.Pool.QueryRow(ctx, `DELETE FROM login_flows WHERE state_hash=$1 AND browser_hash=$2 AND expires_at>now() RETURNING nonce,verifier,invite_hash`, access.Digest(r.URL.Query().Get("state")), access.Digest(browser)).Scan(&nonce, &verifier, &invite)
	if err != nil || r.URL.Query().Get("code") == "" {
		reject()
		return
	}
	tokens, err := a.client.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		reject()
		return
	}
	raw, _ := tokens.Extra("id_token").(string)
	id, err := a.verifier.Verify(ctx, raw)
	if err != nil || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(nonce)) != 1 {
		reject()
		return
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err = id.Claims(&claims); err != nil || !claims.Verified {
		reject()
		return
	}
	session, err := a.store.StartSession(ctx, access.Identity{Issuer: id.Issuer, Subject: id.Subject, Email: claims.Email}, invite)
	if err != nil {
		if seatLimit(err) {
			http.Redirect(w, r, "/workspace?error=seats", http.StatusSeeOther)
		} else if errors.Is(err, access.ErrInvite) {
			http.Redirect(w, r, "/workspace?error=invitation", http.StatusSeeOther)
		} else {
			reject()
		}
		return
	}
	a.cookie(w, "session", session, 12*60*60)
	http.Redirect(w, r, "/workspace", http.StatusSeeOther)
}
