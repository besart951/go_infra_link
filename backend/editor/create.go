package editor

import (
	"context"
	"errors"
	"maps"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type NewRow struct {
	Kind        string            `json:"kind"`
	ParentID    string            `json:"parentId"`
	Values      map[string]string `json:"values"`
	OperationID string            `json:"operationId"`
	SystemID    string            `json:"systemId,omitempty"`
}

func (s Store) Create(ctx context.Context, token, project string, input NewRow) (Change, error) {
	var result Change
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		result, err = CreateTx(ctx, tx, token, project, input)
		return err
	})
	return result, err
}

func CreateTx(ctx context.Context, tx pgx.Tx, token, project string, input NewRow) (Change, error) {
	return CreateTxHash(ctx, tx, access.Digest(token), project, input)
}

func CreateTxHash(ctx context.Context, tx pgx.Tx, key []byte, project string, input NewRow) (Change, error) {
	return createWithOrigin(ctx, tx, key, project, input, manualAlarm, "", true)
}
func CreateCopiedTxHash(ctx context.Context, tx pgx.Tx, key []byte, project string, input NewRow) (Change, error) {
	return createWithOrigin(ctx, tx, key, project, input, copiedAlarm, "", true)
}
func createWithOrigin(ctx context.Context, tx pgx.Tx, key []byte, project string, input NewRow, origin alarmOrigin, previousAlarm string, checkNumber bool) (Change, error) {
	var result Change
	a, err := access.ScopeHash(ctx, tx, key, project)
	if err != nil {
		return result, err
	}
	if !a.CanWrite {
		return result, access.ErrDenied
	}
	if len(input.OperationID) < 16 || len(input.OperationID) > 128 {
		return result, access.ErrInput
	}
	if err = LockEquipment(ctx, tx, a.Tenant); err != nil {
		return result, err
	}
	storage := project
	if input.Kind == "bacnet" && input.ParentID != "" {
		storage, err = StorageProject(ctx, tx, a.Tenant, project, input.ParentID)
		if err != nil {
			return result, err
		}
	}
	var cursor int64
	if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE", a.Tenant, project).Scan(&cursor); err != nil {
		return result, err
	}
	var field, marker string
	err = tx.QueryRow(ctx, "SELECT cursor,row_after,field,after_value FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND operation_id=$4", a.Tenant, project, a.Person, input.OperationID).Scan(&result.Cursor, &result.Row, &field, &marker)
	if err == nil {
		matches := marker == input.SystemID && maps.Equal(result.Row.Values, input.Values)
		if input.Kind == "bacnet" {
			matches = input.SystemID == "" && sameCreateValues(result.Row.Values, input.Values, marker)
		}
		if field != "@create" || result.Row.Kind != input.Kind || result.Row.ParentID != input.ParentID || !matches {
			return result, ErrOperation
		}
		if _, err = StorageProject(ctx, tx, a.Tenant, project, result.Row.ID); err != nil {
			return Change{}, err
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	required := []string{"designation", "name"}
	switch input.Kind {
	case "bacnet":
		if input.SystemID != "" {
			return result, Invalid{Field: "systemId"}
		}
		if input.ParentID == "" {
			return result, Invalid{Field: "parentId"}
		}
		required = []string{"fixedText", "softwareType", "softwareNumber"}
	case "device":
		if input.SystemID != "" {
			var visible bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND kind='system')`, a.Tenant, a.Project, input.SystemID).Scan(&visible)
			if err != nil {
				return result, err
			}
			if !visible {
				return result, Invalid{Field: "systemId"}
			}
		}
		if input.ParentID != "" {
			return result, Invalid{Field: "parentId"}
		}
	default:
		return result, Invalid{Field: "kind"}
	}
	for _, f := range required {
		if !valid(input.Kind, f, input.Values[f]) {
			return result, Invalid{Field: f}
		}
	}

	row := Row{Kind: input.Kind, ParentID: input.ParentID, Values: maps.Clone(input.Values), Revision: 1}
	for field, value := range row.Values {
		if field == "alarm" && row.Kind == "bacnet" {
			row.Values[field], err = prepareAlarm(ctx, tx, a.Tenant, value, previousAlarm, origin)
		} else {
			err = validateField(ctx, tx, a, row, field, value)
		}
		if err != nil {
			return result, err
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields) VALUES($1,$2,$3,NULLIF($4,'')::uuid,$5) RETURNING id::text`, a.Tenant, storage, input.Kind, input.ParentID, row.Values).Scan(&row.ID)
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		if pe.Code == "23503" || pe.Code == "22P02" {
			return result, Invalid{Field: "parentId"}
		}
		if pe.Code == "23505" {
			if input.Kind == "device" {
				return result, Invalid{Field: "designation", Reason: "duplicate"}
			}
			return result, Invalid{Field: "softwareNumber", Reason: "duplicate"}
		}
	}
	if err != nil {
		return result, err
	}
	if input.SystemID != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO device_assignments(tenant_id,project_id,device_id,system_id) VALUES($1,$2,$3,$4)`, a.Tenant, storage, row.ID, input.SystemID); err != nil {
			return result, err
		}
		if checkNumber && row.Values["number"] != "" {
			if err := ValidateApparatNumber(ctx, tx, a.Tenant, row.ID); err != nil {
				return result, err
			}
		}
	}
	result = Change{row, cursor + 1}
	marker = input.SystemID
	if input.Kind == "bacnet" {
		marker = alarmDigest(input.Values["alarm"])
	}
	return result, record(ctx, tx, a, result, Edit{RowID: row.ID, Field: "@create", Value: marker, OperationID: input.OperationID}, "")
}

func record(ctx context.Context, tx pgx.Tx, a access.Actor, change Change, e Edit, before string) error {
	if _, err := tx.Exec(ctx, "UPDATE project_streams SET cursor=$3 WHERE tenant_id=$1 AND project_id=$2", a.Tenant, a.Project, change.Cursor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO editor_changes(tenant_id,project_id,cursor,actor_id,operation_id,row_id,field,before_value,after_value,expected_revision,row_after)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, a.Tenant, a.Project, change.Cursor, a.Person, e.OperationID, e.RowID, e.Field, before, e.Value, e.ExpectedRevision, change.Row)
	if err != nil {
		return err
	}
	device := change.Row.ParentID
	if device == "" {
		device = change.Row.ID
	}
	return InvalidatePeers(ctx, tx, a.Tenant, a.Project, device)
}
