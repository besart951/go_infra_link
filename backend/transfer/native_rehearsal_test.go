package transfer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This disposable source fixture models the CLinks field-device scope and
// version columns independently of the standalone editor. The companion log
// holds the reviewed reverse mapping and the target's acknowledged actor/time.
type legacyTrial struct {
	pool                    *pgxpool.Pool
	scope                   LegacyScope
	tenant, project, device string
}

const trialApp = "b64b543b-c532-48bf-aa12-6c2827df0101"
const otherTrialScope = "b70dfaef-1e1e-46f8-a9db-34490e1ef60b"
const trialScope = "eef0902b-8aa0-489d-a53d-4cf57b9189a2"

func newLegacyTrial(t *testing.T, pool *pgxpool.Pool, tenant, project, device, other string) legacyTrial {
	t.Helper()
	ctx := t.Context()
	l := legacyTrial{pool, LegacyScope{trialApp, tenant, trialScope}, tenant, project, device}
	_, err := pool.Exec(ctx, `CREATE TABLE rehearsal_scope(application_id uuid,application_tenant_id uuid,tenant_id uuid,frozen boolean NOT NULL DEFAULT false,PRIMARY KEY(application_id,application_tenant_id,tenant_id));
 CREATE TABLE infralink_facilities(application_id uuid,application_tenant_id uuid,tenant_id uuid,id uuid,kind text,name text,version bigint NOT NULL,PRIMARY KEY(application_id,application_tenant_id,tenant_id,id),FOREIGN KEY(application_id,application_tenant_id,tenant_id) REFERENCES rehearsal_scope);
 CREATE TABLE rehearsal_return_log(application_id uuid,application_tenant_id uuid,tenant_id uuid,project_id uuid,device_id uuid,actor_id uuid,operation_id text,before_name text,after_name text,version bigint,occurred_at timestamptz,PRIMARY KEY(application_id,application_tenant_id,tenant_id,project_id,actor_id,operation_id));`)
	if err != nil {
		t.Fatal(err)
	}
	for company, appTenant := range map[string]string{tenant: trialScope, other: otherTrialScope} {
		if _, err = pool.Exec(ctx, "INSERT INTO rehearsal_scope(application_id,application_tenant_id,tenant_id) VALUES($1,$2,$3)", trialApp, appTenant, company); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, "INSERT INTO infralink_facilities VALUES($1,$2,$3,$4,'field_device','Temperatur',1)", trialApp, appTenant, company, device); err != nil {
			t.Fatal(err)
		}
	}
	return l
}
func (l legacyTrial) freeze(t *testing.T, frozen bool) {
	t.Helper()
	tag, err := l.pool.Exec(t.Context(), "UPDATE rehearsal_scope SET frozen=$4 WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3", l.scope.Application, l.scope.ApplicationTenant, l.scope.Company, frozen)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("legacy freeze", err)
	}
}
func (l legacyTrial) read(t *testing.T) (string, int64) {
	t.Helper()
	var name string
	var version int64
	err := l.pool.QueryRow(t.Context(), "SELECT name,version FROM infralink_facilities WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3 AND id=$4 AND kind='field_device'", l.scope.Application, l.scope.ApplicationTenant, l.scope.Company, l.device).Scan(&name, &version)
	if err != nil {
		t.Fatal(err)
	}
	return name, version
}

type legacyEdit struct {
	actor, operation, before, after string
	previous                        int64
	when                            time.Time
}

// Normal legacy edits require an open company. A reviewed rollback is admitted
// only while frozen and checks the independent company, before value and version.
func (l legacyTrial) save(ctx context.Context, edit legacyEdit, rollback bool) error {
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		var frozen bool
		if err := tx.QueryRow(ctx, "SELECT frozen FROM rehearsal_scope WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3 FOR SHARE", l.scope.Application, l.scope.ApplicationTenant, l.scope.Company).Scan(&frozen); err != nil {
			return err
		}
		if frozen != rollback {
			return ErrActive
		}
		tag, err := tx.Exec(ctx, `UPDATE infralink_facilities SET name=$5,version=version+1 WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3 AND id=$4 AND name=$6 AND version=$7 AND kind='field_device'`, l.scope.Application, l.scope.ApplicationTenant, l.scope.Company, l.device, edit.after, edit.before, edit.previous)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrChanged
		}
		_, err = tx.Exec(ctx, "INSERT INTO rehearsal_return_log VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", l.scope.Application, l.scope.ApplicationTenant, l.scope.Company, l.project, l.device, edit.actor, edit.operation, edit.before, edit.after, edit.previous+1, edit.when)
		return err
	})
}

func (l legacyTrial) acknowledged(t *testing.T, target *pgxpool.Pool, operation string) legacyEdit {
	t.Helper()
	var edit legacyEdit
	err := target.QueryRow(t.Context(), `SELECT actor_id::text,operation_id,before_value,after_value,expected_revision,occurred_at
 FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND row_id=$3 AND field='name' AND operation_id=$4`, l.tenant, l.project, l.device, operation).Scan(&edit.actor, &edit.operation, &edit.before, &edit.after, &edit.previous, &edit.when)
	if err != nil {
		t.Fatal(err)
	}
	return edit
}

func (l legacyTrial) compareReturn(t *testing.T, edit legacyEdit, other legacyTrial) {
	t.Helper()
	name, v := l.read(t)
	if name != edit.after || v != edit.previous+1 {
		t.Fatal("legacy source lost the accepted version")
	}
	var actor, before, after string
	var when time.Time
	err := l.pool.QueryRow(t.Context(), "SELECT actor_id::text,occurred_at,before_name,after_name FROM rehearsal_return_log WHERE application_id=$1 AND application_tenant_id=$2 AND tenant_id=$3 AND project_id=$4 AND device_id=$5 AND operation_id=$6 AND version=$7", l.scope.Application, l.scope.ApplicationTenant, l.scope.Company, l.project, l.device, edit.operation, v).Scan(&actor, &when, &before, &after)
	if err != nil || actor != edit.actor || before != edit.before || after != edit.after || !when.Equal(edit.when) {
		t.Fatal("source return audit", err)
	}
	if err = l.save(t.Context(), edit, true); !errors.Is(err, ErrChanged) {
		t.Fatal("stale reverse mapping", err)
	}
	name, v = other.read(t)
	if name != "Andere Firma" || v != 2 {
		t.Fatal("other company's colliding device was overwritten")
	}
}
