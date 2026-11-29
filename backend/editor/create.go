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
}

func (s Store) Create(ctx context.Context, token, project string, input NewRow) (Change, error) {
	var result Change
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}
		if len(input.OperationID) < 16 || len(input.OperationID) > 128 {
			return access.ErrInput
		}
		var cursor int64
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE", a.Tenant, project).Scan(&cursor); err != nil {
			return err
		}
		var field string
		err = tx.QueryRow(ctx, "SELECT cursor,row_after,field FROM editor_changes WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND operation_id=$4", a.Tenant, project, a.Person, input.OperationID).Scan(&result.Cursor, &result.Row, &field)
		if err == nil {
			if field != "@create" || result.Row.Kind != input.Kind || result.Row.ParentID != input.ParentID || !maps.Equal(result.Row.Values, input.Values) {
				return ErrOperation
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		required := []string{"designation", "name"}
		switch input.Kind {
		case "bacnet":
			if input.ParentID == "" {
				return Invalid{"parentId"}
			}
			required = []string{"fixedText", "softwareType", "softwareNumber"}
		case "device":
			if input.ParentID != "" {
				return Invalid{"parentId"}
			}
		default:
			return Invalid{"kind"}
		}
		for _, f := range required {
			if !valid(input.Kind, f, input.Values[f]) {
				return Invalid{f}
			}
		}
		if len(input.Values) != len(required) {
			return access.ErrInput
		}
		row := Row{Kind: input.Kind, ParentID: input.ParentID, Values: input.Values, Revision: 1}
		err = tx.QueryRow(ctx, `INSERT INTO editor_rows(tenant_id,project_id,kind,parent_id,fields) VALUES($1,$2,$3,NULLIF($4,'')::uuid,$5) RETURNING id::text`, a.Tenant, project, input.Kind, input.ParentID, input.Values).Scan(&row.ID)
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			if pe.Code == "23503" || pe.Code == "22P02" {
				return Invalid{"parentId"}
			}
			if pe.Code == "23505" {
				if input.Kind == "device" {
					return Invalid{"designation"}
				}
				return Invalid{"softwareNumber"}
			}
		}
		if err != nil {
			return err
		}
		result = Change{row, cursor + 1}
		return record(ctx, tx, a, result, Edit{RowID: row.ID, Field: "@create", OperationID: input.OperationID}, "")
	})
	return result, err
}

func record(ctx context.Context, tx pgx.Tx, a access.Actor, change Change, e Edit, before string) error {
	if _, err := tx.Exec(ctx, "UPDATE project_streams SET cursor=$3 WHERE tenant_id=$1 AND project_id=$2", a.Tenant, a.Project, change.Cursor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO editor_changes(tenant_id,project_id,cursor,actor_id,operation_id,row_id,field,before_value,after_value,expected_revision,row_after)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, a.Tenant, a.Project, change.Cursor, a.Person, e.OperationID, e.RowID, e.Field, before, e.Value, e.ExpectedRevision, change.Row)
	return err
}
