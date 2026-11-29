package access

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
)

func TestTwoCompaniesAndRevocation(t *testing.T) {
	ctx := context.Background()
	store := Store{testdb.Open(t)}
	issuer := "https://fixture.invalid/" + rand.Text()
	suffix := rand.Text()
	identity := func(user string) Identity { return Identity{issuer, user, user + suffix + "@example.test"} }
	login := func(who string, secret string) string {
		t.Helper()
		var hash []byte
		if secret != "" {
			hash = Digest(secret)
		}
		token, err := store.StartSession(ctx, identity(who), hash)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	workspace := func(token string) Workspace {
		t.Helper()
		ws, err := store.Workspace(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return ws
	}
	alice, bob := login("alice", ""), login("bob", "")
	a, b := workspace(alice), workspace(bob)
	if len(a.Projects) != 1 || len(b.Projects) != 1 || a.TenantID == b.TenantID || a.ProjectID == b.ProjectID {
		t.Fatal("demo isolation")
	}
	if again := workspace(login("alice", "")); again.TenantID != a.TenantID || len(again.Projects) != 1 {
		t.Fatal("duplicate demo")
	}
	scope := func(token, id string) (Actor, error) {
		var actor Actor
		err := pgx.BeginFunc(ctx, store.Pool, func(tx pgx.Tx) error { var err error; actor, err = Scope(ctx, tx, token, id); return err })
		return actor, err
	}
	if _, err := scope(bob, a.ProjectID); !errors.Is(err, ErrDenied) {
		t.Fatalf("foreign project: %v", err)
	}
	if err := store.Select(ctx, alice, b.TenantID); !errors.Is(err, ErrDenied) {
		t.Fatal("foreign company selection")
	}
	invite, _, err := store.Invite(ctx, alice, a.ProjectID, identity("bob").Email, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.StartSession(ctx, identity("wrong"), Digest(invite)); !errors.Is(err, ErrInvite) {
		t.Fatalf("invitation identity: %v", err)
	}
	alias := identity("bob")
	alias.Subject = "another-subject"
	if _, err = store.StartSession(ctx, alias, Digest(invite)); !errors.Is(err, ErrInvite) {
		t.Fatalf("known recipient identity binding: %v", err)
	}
	joined := login("bob", invite)
	again := workspace(login("bob", invite))
	if len(again.Tenants) != 2 || again.TenantID != a.TenantID || again.ProjectID != a.ProjectID || !again.Projects[0].CanWrite {
		t.Fatal("invited project selection or repeated acceptance")
	}
	multi := login("bob", "")
	unselected := workspace(multi)
	if len(unselected.Tenants) != 2 || unselected.TenantID != "" || len(unselected.Projects) != 0 {
		t.Fatal("ambiguous tenant")
	}
	if err = store.Select(ctx, multi, b.TenantID); err != nil {
		t.Fatal(err)
	}
	if ws := workspace(multi); ws.TenantID != b.TenantID || len(ws.Projects) != 1 {
		t.Fatal("tenant switch")
	}
	if _, _, err = store.Invite(ctx, joined, a.ProjectID, identity("chris").Email, "reader"); !errors.Is(err, ErrDenied) {
		t.Fatal("editor invitation")
	}
	actor, err := scope(joined, a.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	restrict := []PhaseGrant{{"planning", false}}
	if err = store.ChangeMember(ctx, alice, a.ProjectID, actor.Person, MemberChange{"editor", &restrict}); err != nil {
		t.Fatal(err)
	}
	if perm, err := scope(joined, a.ProjectID); err != nil || perm.CanWrite {
		t.Fatalf("phase read access: %v", err)
	}
	restrict = nil
	if err = store.ChangeMember(ctx, alice, a.ProjectID, actor.Person, MemberChange{"editor", &restrict}); err != nil {
		t.Fatal(err)
	}
	if _, err = scope(joined, a.ProjectID); !errors.Is(err, ErrDenied) {
		t.Fatalf("phase exclusion: %v", err)
	}
	if ws := workspace(joined); len(ws.Projects) != 0 || ws.ProjectID != "" {
		t.Fatal("revoked phase exposed")
	}
	if err = store.ChangeMember(ctx, alice, a.ProjectID, actor.Person, MemberChange{Role: "removed"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.StartSession(ctx, identity("bob"), Digest(invite)); !errors.Is(err, ErrInvite) {
		t.Fatalf("replayed after removal: %v", err)
	}
	for _, expired := range []bool{false, true} {
		link, id, err := store.Invite(ctx, alice, a.ProjectID, identity("chris").Email, "reader")
		if err != nil {
			t.Fatal(err)
		}
		if expired {
			_, err = store.Pool.Exec(ctx, "UPDATE invitations SET expires_at=now() WHERE id=$1", id)
		} else {
			err = store.RevokeInvitation(ctx, alice, a.ProjectID, id)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err = store.StartSession(ctx, identity("chris"), Digest(link)); !errors.Is(err, ErrInvite) {
			t.Fatalf("invalid invitation: %v", err)
		}
	}
	if _, err = store.Pool.Exec(ctx, "DELETE FROM memberships WHERE tenant_id=$1 AND person_id=$2", a.TenantID, actor.Person); err != nil {
		t.Fatal(err)
	}
	remaining := workspace(joined)
	if len(remaining.Tenants) != 1 || remaining.Tenants[0].ID != b.TenantID || remaining.TenantID != "" || len(remaining.Projects) != 0 {
		t.Fatal("revoked active tenant")
	}
	if err = store.Select(ctx, joined, b.TenantID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE sessions SET expires_at=now() WHERE token_hash=$1", "DELETE FROM sessions WHERE token_hash=$1"} {
		session := login("alice", "")
		if _, err = store.Pool.Exec(ctx, q, Digest(session)); err != nil {
			t.Fatal(err)
		}
		if _, err = store.Workspace(ctx, session); !errors.Is(err, ErrSession) {
			t.Fatal("invalid session workspace")
		}
		if _, err = scope(session, a.ProjectID); !errors.Is(err, ErrSession) {
			t.Fatal("invalid session project")
		}
	}
}
