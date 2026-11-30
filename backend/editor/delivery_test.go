package editor

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/testdb"
	"github.com/jackc/pgx/v5"
)

func TestCustomerConversionCreationAndRevokedDelivery(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	accounts := access.Store{Pool: pool}
	s := Store{pool}
	id := rand.Text()
	who := access.Identity{Issuer: "fixture", Subject: id, Email: id + "@example.test"}
	demo, err := accounts.StartSession(ctx, who, nil)
	if err != nil {
		t.Fatal(err)
	}
	old, err := accounts.Workspace(ctx, demo)
	if err != nil {
		t.Fatal(err)
	}
	var paid access.Destination
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		paid, err = access.ProvisionCustomer(ctx, tx, access.CustomerStart{Reference: id, Email: who.Email, Company: "Bergplanung", Project: "Erstes Projekt"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	token, err := accounts.StartSession(ctx, who, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := accounts.Workspace(ctx, token)
	if err != nil || ws.TenantID != paid.Tenant || ws.ProjectID != paid.Project || ws.TenantID == old.TenantID {
		t.Fatalf("conversion landing %v %+v", err, ws)
	}
	newDevice := NewRow{Kind: "device", Values: map[string]string{"designation": "R01", "name": "Raumfühler"}, OperationID: rand.Text()}
	device, err := s.Create(ctx, token, paid.Project, newDevice)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.Create(ctx, token, paid.Project, newDevice)
	if err != nil || replay.Cursor != device.Cursor || replay.Row.ID != device.Row.ID {
		t.Fatal("duplicate creation", err)
	}
	values := map[string]string{"fixedText": strings.Repeat("ü", 250), "softwareType": "LP", "softwareNumber": "0"}
	child, err := s.Create(ctx, token, paid.Project, NewRow{Kind: "bacnet", ParentID: device.Row.ID, Values: values, OperationID: rand.Text()})
	if err != nil || child.Cursor != 2 {
		t.Fatal("linked object", err)
	}
	for _, v := range []string{"65535", "65536"} {
		if valid("bacnet", "softwareNumber", v) != (v == "65535") {
			t.Fatal("software number bounds")
		}
	}
	// A backlog of 65 committed edits forces a snapshot instead of partial delivery.
	for i := 0; i < 65; i++ {
		device, err = s.Save(ctx, token, paid.Project, Edit{device.Row.ID, "name", "Raumfühler", device.Row.Revision, rand.Text()})
		if err != nil {
			t.Fatal(err)
		}
	}
	connection := ""
	if next, err := s.poll(ctx, token, paid.Project, 0, &connection); err != nil || !next.Reset || len(next.Changes) != 0 {
		t.Fatalf("backlog: %+v %v", next, err)
	}
	// A revoker cannot commit halfway through an authorized frame. Once it commits,
	// an already-fetched next frame is refused before its send callback is reached.
	sending, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- s.deliver(ctx, token, paid.Project, func(access.Actor) error { close(sending); <-release; return nil })
	}()
	<-sending
	revoked := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", access.Digest(token))
		revoked <- err
	}()
	select {
	case <-revoked:
		close(release)
		t.Fatal("revoked in mid-frame")
	case <-time.After(40 * time.Millisecond):
	}
	close(release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = <-revoked; err != nil {
		t.Fatal(err)
	}
	err = s.deliver(ctx, token, paid.Project, func(access.Actor) error { t.Error("frame sent after revocation"); return nil })
	if !errors.Is(err, access.ErrSession) {
		t.Fatal("revoked frame", err)
	}
}
