// Package editor persists versioned project edits and their ordered history.
package editor

import (
	"context"
	"errors"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }
type Row struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	ParentID string            `json:"parentId"`
	Revision int64             `json:"revision"`
	Values   map[string]string `json:"values"`
}
type Snapshot struct {
	Cursor   int64 `json:"cursor"`
	CanWrite bool  `json:"canWrite"`
	Rows     []Row `json:"rows"`
}
type Edit struct {
	RowID            string `json:"rowId"`
	Field            string `json:"field"`
	Value            string `json:"value"`
	ExpectedRevision int64  `json:"expectedRevision"`
	OperationID      string `json:"operationId"`
}
type Change struct {
	Row    Row   `json:"row"`
	Cursor int64 `json:"cursor"`
}
type Conflict struct{ Current Row }

func (Conflict) Error() string { return "conflict" }

// Invalid names the rejected field and, where known, why: format, range, duplicate or reference.
type Invalid struct{ Field, Reason string }

func (Invalid) Error() string { return "invalid_value" }

var ErrOperation = errors.New("operation_reused")

const rowColumns = "id::text,kind,coalesce(parent_id::text,''),revision,fields"

func (s Store) Snapshot(ctx context.Context, token, project string) (Snapshot, error) {
	var result Snapshot
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		result.CanWrite = a.CanWrite
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, project).Scan(&result.Cursor); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+rowColumns+" FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 ORDER BY kind DESC,id", a.Tenant, project)
		if err != nil {
			return err
		}
		result.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Row])
		return err
	})
	return result, err
}

// Locking the project cursor serializes commits in delivery order. A rolled-back
// edit consumes neither a revision nor a cursor, even with multiple API replicas.
func (s Store) Save(ctx context.Context, token, project string, e Edit) (Change, error) {
	var saved Change
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		saved, err = SaveTx(ctx, tx, token, project, e)
		return err
	})
	return saved, err
}

func SaveTx(ctx context.Context, tx pgx.Tx, token, project string, e Edit) (Change, error) {
	return SaveTxHash(ctx, tx, access.Digest(token), project, e)
}

func SaveTxHash(ctx context.Context, tx pgx.Tx, key []byte, project string, e Edit) (Change, error) {
	return saveWithOrigin(ctx, tx, key, project, e, manualAlarm, true)
}

// ImportTxHash labels changed workbook values using the verified worker context.
func ImportTxHash(ctx context.Context, tx pgx.Tx, key []byte, project string, e Edit) (Change, error) {
	return saveWithOrigin(ctx, tx, key, project, e, importedAlarm, true)
}
func saveWithOrigin(ctx context.Context, tx pgx.Tx, key []byte, project string, e Edit, origin alarmOrigin, checkNumber bool) (Change, error) {
	var saved Change
	a, err := access.ScopeHash(ctx, tx, key, project)
	if err != nil {
		return saved, err
	}
	if !a.CanWrite {
		return saved, access.ErrDenied
	}
	if len(e.OperationID) < 16 || len(e.OperationID) > 128 || e.ExpectedRevision < 1 {
		return saved, access.ErrInput
	}
	if err = LockEquipment(ctx, tx, a.Tenant); err != nil {
		return saved, err
	}
	storage, err := StorageProject(ctx, tx, a.Tenant, project, e.RowID)
	if err != nil {
		return saved, err
	}
	var cursor int64
	if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE", a.Tenant, project).Scan(&cursor); err != nil {
		return saved, err
	}
	var prev Edit
	err = tx.QueryRow(ctx, `SELECT cursor,row_after,row_id::text,field,after_value,expected_revision FROM editor_changes
    WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND operation_id=$4`, a.Tenant, project, a.Person, e.OperationID).
		Scan(&saved.Cursor, &saved.Row, &prev.RowID, &prev.Field, &prev.Value, &prev.ExpectedRevision)
	if err == nil {
		prev.OperationID = e.OperationID
		if prev != e {
			return saved, ErrOperation
		}
		return saved, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return saved, err
	}
	var row Row
	err = tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 FOR UPDATE", a.Tenant, storage, e.RowID).Scan(&row.ID, &row.Kind, &row.ParentID, &row.Revision, &row.Values)
	if errors.Is(err, pgx.ErrNoRows) {
		return saved, access.ErrDenied
	}
	if err != nil {
		return saved, err
	}

	if row.Revision != e.ExpectedRevision {
		return saved, Conflict{row}
	}
	before := row.Values[e.Field]
	stored := e.Value
	if e.Field == "alarm" && row.Kind == "bacnet" {
		stored, err = prepareAlarm(ctx, tx, a.Tenant, e.Value, before, origin)
	} else {
		err = validateField(ctx, tx, a, row, e.Field, e.Value)
	}
	if err != nil {
		return saved, err
	}
	row.Values[e.Field] = stored
	row.Revision++
	_, err = tx.Exec(ctx, "UPDATE editor_rows SET fields=$4,revision=$5 WHERE tenant_id=$1 AND project_id=$2 AND id=$3", a.Tenant, storage, row.ID, row.Values, row.Revision)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return saved, Invalid{Field: e.Field, Reason: "duplicate"}
	}
	if err != nil {
		return saved, err
	}
	if checkNumber && row.Kind == "device" && numberingField(e.Field) && before != e.Value {
		if err := ValidateApparatNumber(ctx, tx, a.Tenant, row.ID); err != nil {
			return saved, err
		}
	}
	saved = Change{Row: row, Cursor: cursor + 1}
	return saved, record(ctx, tx, a, saved, e, before)
}
