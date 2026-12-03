package notices

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
)

func TestNoticesFollowAccess(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	s := Store{pool}
	accounts := access.Store{Pool: pool}
	login := func(invite []byte) (string, string) {
		t.Helper()
		id := rand.Text()
		email := id + "@example.test"
		token, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: id, Email: email}, invite)
		if err != nil {
			t.Fatal(err)
		}
		return token, email
	}
	owner, _ := login(nil)
	ws, err := accounts.Workspace(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	project := ws.ProjectID
	inbox, err := s.Inbox(ctx, owner)
	if err != nil || inbox.Unread != 0 || len(inbox.Notices) != 0 {
		t.Fatalf("own project announced %+v %v", inbox, err)
	}

	guestID := rand.Text()
	guestEmail := guestID + "@example.test"
	secret, _, err := accounts.Invite(ctx, owner, project, guestEmail, "editor")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := accounts.StartSession(ctx, access.Identity{Issuer: "fixture", Subject: guestID, Email: guestEmail}, access.Digest(secret))
	if err != nil {
		t.Fatal(err)
	}
	inbox, err = s.Inbox(ctx, owner)
	if err != nil || inbox.Unread != 1 || inbox.Notices[0].Kind != "invitation.accepted" || !strings.EqualFold(inbox.Notices[0].Subject, guestEmail) || inbox.Notices[0].ProjectName == "" {
		t.Fatalf("owner inbox %+v %v", inbox, err)
	}
	added, err := s.Inbox(ctx, guest)
	if err != nil || added.Unread != 1 || added.Notices[0].Kind != "project.added" || added.Notices[0].ProjectID != project {
		t.Fatalf("guest inbox %+v %v", added, err)
	}

	// Others cannot mark the guest's notice; the guest can.
	if err = s.MarkRead(ctx, owner, []string{added.Notices[0].ID}, false); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Inbox(ctx, guest); again.Unread != 1 {
		t.Fatal("foreign read marker")
	}
	if err = s.MarkRead(ctx, guest, nil, false); !errors.Is(err, access.ErrInput) {
		t.Fatal("empty read request accepted")
	}
	if err = s.MarkRead(ctx, guest, []string{"x"}, false); !errors.Is(err, access.ErrInput) {
		t.Fatal("malformed id accepted")
	}
	if err = s.MarkRead(ctx, guest, nil, true); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Inbox(ctx, guest); again.Unread != 0 || again.Notices[0].Read == nil {
		t.Fatal("read marker missing")
	}

	// A removed member keeps the notice but no longer sees which project it was.
	var person string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM identities WHERE email=lower($1)", guestEmail).Scan(&person); err != nil {
		t.Fatal(err)
	}
	if err = accounts.ChangeMember(ctx, owner, project, person, access.MemberChange{Role: "removed"}); err != nil {
		t.Fatal(err)
	}
	after, err := s.Inbox(ctx, guest)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Notices) != 1 || after.Notices[0].ProjectID != "" || after.Notices[0].ProjectName != "" {
		t.Fatalf("removed member still sees the project %+v", after.Notices)
	}
	if _, err = s.Inbox(ctx, "missing"); !errors.Is(err, access.ErrSession) {
		t.Fatal("anonymous inbox", err)
	}
}
