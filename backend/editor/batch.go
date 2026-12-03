package editor

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const deletedField = "@deleted"

type RowDraft struct {
	ID               string            `json:"id"`
	ExpectedRevision int64             `json:"expectedRevision"`
	Values           map[string]string `json:"values"`
	Delete           bool              `json:"delete"`
	Reconcile        bool              `json:"reconcile,omitempty"`
}

type DraftTemplate struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Index   int    `json:"index"`
}

type NewDraft struct {
	SystemID string            `json:"systemId,omitempty"`
	Template *DraftTemplate    `json:"templateSource,omitempty"`
	DraftID  string            `json:"draftId"`
	Kind     string            `json:"kind"`
	ParentID string            `json:"parentId"`
	Values   map[string]string `json:"values"`
}

type Batch struct {
	OperationID string     `json:"operationId"`
	Rows        []RowDraft `json:"rows"`
	Creates     []NewDraft `json:"creates"`
}

type BatchResult struct {
	Changes    []Change          `json:"changes"`
	CreatedIDs map[string]string `json:"createdIds,omitempty"`
}

type BatchError struct {
	ID  string
	Err error
}

func (e BatchError) Error() string { return e.Err.Error() }
func (e BatchError) Unwrap() error { return e.Err }

func (s Store) SaveBatch(ctx context.Context, token, project string, batch Batch) (BatchResult, error) {
	var result BatchResult
	if !uuidText(batch.OperationID) || len(batch.Rows)+len(batch.Creates) == 0 || len(batch.Rows)+len(batch.Creates) > 500 {
		return result, access.ErrInput
	}
	data, err := json.Marshal(batch)
	if err != nil {
		return result, err
	}
	digest := sha256.Sum256(data)
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}

		if err = LockEquipment(ctx, tx, a.Tenant); err != nil {
			return err
		}
		// Lock the same clock as ordinary saves. No operation or replay can
		// observe partial mutations or reserve a cursor in the middle.
		var cursor int64
		if err = tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE", a.Tenant, project).Scan(&cursor); err != nil {
			return err
		}
		var match bool
		err = tx.QueryRow(ctx, "SELECT request_digest=$5 FROM editor_batch_receipts WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND operation_id=$4",
			a.Tenant, project, a.Person, batch.OperationID, digest[:]).Scan(&match)
		if err == nil {
			if !match {
				return ErrOperation
			}
			result.Changes = []Change{}
			result.CreatedIDs, err = replayCreatedIDs(ctx, tx, a, batch)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, "SET CONSTRAINTS editor_bacnet_address_unique DEFERRED"); err != nil {
			return err
		}
		result, err = saveBatch(ctx, tx, token, a, batch)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "SET CONSTRAINTS editor_bacnet_address_unique IMMEDIATE"); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "editor_bacnet_address_unique" {
				return Invalid{Field: "softwareNumber", Reason: "duplicate"}
			}
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO editor_batch_receipts(tenant_id,project_id,actor_id,operation_id,request_digest) VALUES($1,$2,$3,$4,$5)",
			a.Tenant, project, a.Person, batch.OperationID, digest[:])
		return err
	})
	return result, err
}

// A lost acknowledgement must resolve the same client draft IDs on retry.
// Only return identities still visible to this actor through this project.
func replayCreatedIDs(ctx context.Context, tx pgx.Tx, a access.Actor, batch Batch) (map[string]string, error) {
	if len(batch.Creates) == 0 {
		return nil, nil
	}
	ids := make([]string, len(batch.Creates))
	for i, draft := range batch.Creates {
		ids[i] = draft.DraftID
	}
	rows, err := tx.Query(ctx, `SELECT d.draft_id, r.id::text FROM unnest($5::text[]) WITH ORDINALITY AS d(draft_id,pos)
	  JOIN editor_changes c ON c.tenant_id=$1 AND c.project_id=$2 AND c.actor_id=$3 AND c.operation_id=$4::text||':create:'||(d.pos-1)::text AND c.field='@create'
	  JOIN project_editor_rows r ON (r.tenant_id,r.project_id,r.id)=(c.tenant_id,c.project_id,c.row_id)`, a.Tenant, a.Project, a.Person, batch.OperationID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	created := make(map[string]string, len(ids))
	for rows.Next() {
		var draft, id string
		if err := rows.Scan(&draft, &id); err != nil {
			return nil, err
		}
		created[draft] = id
	}
	return created, rows.Err()
}

func saveBatch(ctx context.Context, tx pgx.Tx, token string, a access.Actor, batch Batch) (BatchResult, error) {
	result := BatchResult{Changes: []Change{}}
	draftIDs := make(map[string]string, len(batch.Creates))
	seen := make(map[string]bool, len(batch.Rows)+len(batch.Creates))
	pendingReferences := make(map[string]string)
	deletingIDs := []string{}
	key := access.Digest(token)
	type numberCheck struct{ device, draft string }
	numbers := []numberCheck{}
	for i, draft := range batch.Creates {
		if !strings.HasPrefix(draft.DraftID, "draft-") || !uuidText(strings.TrimPrefix(draft.DraftID, "draft-")) || seen[draft.DraftID] {
			return result, access.ErrInput
		}
		seen[draft.DraftID] = true
		parent := draft.ParentID
		if strings.HasPrefix(parent, "draft-") {
			parent = draftIDs[parent]
		}
		values := draft.Values
		if strings.HasPrefix(values["softwareReferenceId"], "draft-") {
			pendingReferences[draft.DraftID] = values["softwareReferenceId"]
			values = maps.Clone(values)
			delete(values, "softwareReferenceId")
		}
		prior, err := draftAlarmSource(ctx, tx, a, draft)
		if err != nil {
			return result, BatchError{draft.DraftID, err}
		}
		change, err := createWithOrigin(ctx, tx, key, a.Project, NewRow{
			Kind: draft.Kind, ParentID: parent, Values: values, SystemID: draft.SystemID,
			OperationID: fmt.Sprintf("%s:create:%d", batch.OperationID, i),
		}, manualAlarm, prior, false)
		if err != nil {
			return result, BatchError{draft.DraftID, err}
		}
		draftIDs[draft.DraftID] = change.Row.ID
		if draft.Kind == "device" && draft.SystemID != "" && values["number"] != "" {
			numbers = append(numbers, numberCheck{change.Row.ID, draft.DraftID})
		}
		result.Changes = append(result.Changes, change)
	}
	for i, draft := range batch.Creates {
		if reference := pendingReferences[draft.DraftID]; reference != "" {
			id := draftIDs[reference]
			if id == "" {
				return result, BatchError{draft.DraftID, Invalid{Field: "softwareReferenceId"}}
			}
			change, err := SaveTx(ctx, tx, token, a.Project, Edit{RowID: draftIDs[draft.DraftID],
				Field: "softwareReferenceId", Value: id, ExpectedRevision: 1,
				OperationID: fmt.Sprintf("%s:create-reference:%d", batch.OperationID, i)})
			if err != nil {
				return result, BatchError{draft.DraftID, err}
			}
			result.Changes[i] = change
		}
	}
	for i, draft := range batch.Rows {
		if seen[draft.ID] || draft.ExpectedRevision < 1 || len(draft.Values) > 32 ||
			(draft.Delete && len(draft.Values) != 0) || (!draft.Delete && len(draft.Values) == 0) || !uuidText(draft.ID) {
			return result, access.ErrInput
		}
		seen[draft.ID] = true
		if draft.Reconcile && draft.Delete {
			return result, access.ErrInput
		}
		if draft.Delete {
			deletingIDs = append(deletingIDs, draft.ID)
			continue
		}
		fields := orderedFields(draft.Values)
		revision, err := expectedBatchRevision(ctx, tx, a, draft)
		if err != nil {
			return result, BatchError{draft.ID, err}
		}
		var change Change
		if slices.ContainsFunc(fields, numberingField) {
			numbers = append(numbers, numberCheck{draft.ID, draft.ID})
		}
		if _, partEdited := draft.Values["systemPartId"]; partEdited {
			if _, typeEdited := draft.Values["apparatId"]; typeEdited {
				// Both catalog selections form one logical change. Clear the old
				// dependent type before validating the new part and its new type.
				cleared, err := saveWithOrigin(ctx, tx, key, a.Project, Edit{
					RowID: draft.ID, Field: "apparatId", Value: "", ExpectedRevision: revision,
					OperationID: fmt.Sprintf("%s:edit:%d:clear-type", batch.OperationID, i),
				}, manualAlarm, false)
				if err != nil {
					return result, BatchError{draft.ID, err}
				}
				revision = cleared.Row.Revision
				if draft.Values["apparatId"] == "" {
					fields = slices.DeleteFunc(fields, func(field string) bool { return field == "apparatId" })
				}
			}
		}
		for j, field := range fields {
			value := draft.Values[field]
			if field == "softwareReferenceId" && strings.HasPrefix(value, "draft-") {
				if id, ok := draftIDs[value]; ok {
					value = id
				}
			}
			var err error
			change, err = saveWithOrigin(ctx, tx, key, a.Project, Edit{
				RowID: draft.ID, Field: field, Value: value, ExpectedRevision: revision,
				OperationID: fmt.Sprintf("%s:edit:%d:%d", batch.OperationID, i, j),
			}, manualAlarm, false)
			if err != nil {
				return result, BatchError{draft.ID, err}
			}
			revision = change.Row.Revision
		}
		result.Changes = append(result.Changes, change)
	}
	// BACnet objects go first, so a device deleted in the same batch does not remove a
	// child that still has its own delete draft; children removed with a device are skipped.
	removed := map[string]bool{}
	for _, devices := range []bool{false, true} {
		for i, draft := range batch.Rows {
			if !draft.Delete || removed[draft.ID] {
				continue
			}
			var kind string
			if err := tx.QueryRow(ctx, "SELECT kind FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3", a.Tenant, a.Project, draft.ID).Scan(&kind); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return result, BatchError{draft.ID, access.ErrDenied}
				}
				return result, err
			}
			if (kind == "device") != devices {
				continue
			}
			changes, err := deleteRow(ctx, tx, a, draft, deletingIDs, fmt.Sprintf("%s:delete:%d", batch.OperationID, i))
			if err != nil {
				return result, BatchError{draft.ID, err}
			}
			for _, change := range changes {
				removed[change.Row.ID] = true
			}
			result.Changes = append(result.Changes, changes...)
		}
	}
	// Check final placements after all rows have moved so a number swap can
	// use a slot that the following row releases inside the same transaction.
	for _, check := range numbers {
		if err := ValidateApparatNumber(ctx, tx, a.Tenant, check.device); err != nil {
			return result, BatchError{check.draft, err}
		}
	}
	result.CreatedIDs = draftIDs
	return result, nil
}

func orderedFields(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	// A device type is scoped by the system part in the same logical draft.
	if i := slices.Index(names, "systemPartId"); i >= 0 {
		copy(names[1:i+1], names[0:i])
		names[0] = "systemPartId"
	}
	return names
}

// deleteRow removes a BACnet object, or a field device together with its
// BACnet objects. A device is deleted only in the project that stores it and
// only while no other project links it; elsewhere it is unlinked instead.
func deleteRow(ctx context.Context, tx pgx.Tx, a access.Actor, draft RowDraft, deletingIDs []string, operation string) ([]Change, error) {
	var kind string
	err := tx.QueryRow(ctx, "SELECT kind FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3", a.Tenant, a.Project, draft.ID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrDenied
	}
	if err != nil {
		return nil, err
	}
	if kind != "device" {
		change, err := deleteBacnet(ctx, tx, a, draft, deletingIDs, operation)
		return []Change{change}, err
	}
	storage, err := StorageProject(ctx, tx, a.Tenant, a.Project, draft.ID)
	if err != nil {
		return nil, err
	}
	// Any other project that can open the device, directly or through a shared system, keeps it.
	var linked bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_devices WHERE tenant_id=$1 AND device_id::text=$2 AND project_id<>$3)", a.Tenant, draft.ID, storage).Scan(&linked); err != nil {
		return nil, err
	}
	if storage != a.Project || linked {
		return nil, Invalid{Field: "delete", Reason: "shared"}
	}
	var row Row
	err = tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 FOR UPDATE",
		a.Tenant, storage, draft.ID).Scan(&row.ID, &row.Kind, &row.ParentID, &row.Revision, &row.Values)
	if err != nil {
		return nil, err
	}
	if row.Revision != draft.ExpectedRevision {
		return nil, Conflict{row}
	}
	type child struct {
		ID       string
		Revision int64
	}
	children, err := collectRows[child](ctx, tx, "SELECT id::text,revision FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND parent_id=$3 ORDER BY id", a.Tenant, storage, row.ID)
	if err != nil {
		return nil, err
	}
	ids := slices.Clone(deletingIDs)
	for _, c := range children {
		ids = append(ids, c.ID)
	}
	var changes []Change
	for i, c := range children {
		change, err := deleteBacnet(ctx, tx, a, RowDraft{ID: c.ID, ExpectedRevision: c.Revision, Delete: true}, ids, fmt.Sprintf("%s:child:%d", operation, i))
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	before, err := json.Marshal(row.Values)
	if err != nil {
		return nil, err
	}
	// The copy log only points at the device; it goes with it.
	if _, err = tx.Exec(ctx, "DELETE FROM copied_devices WHERE tenant_id=$1 AND project_id=$2 AND device_id=$3", a.Tenant, storage, row.ID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id=$3", a.Tenant, storage, row.ID); err != nil {
		return nil, err
	}
	var change Change
	if err = tx.QueryRow(ctx, "SELECT cursor+1 FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, a.Project).Scan(&change.Cursor); err != nil {
		return nil, err
	}
	row.Revision++
	row.Values = map[string]string{deletedField: "true"}
	change.Row = row
	if err = record(ctx, tx, a, change, Edit{RowID: row.ID, Field: "@delete", ExpectedRevision: draft.ExpectedRevision, OperationID: operation}, string(before)); err != nil {
		return nil, err
	}
	return append(changes, change), nil
}

func collectRows[T any](ctx context.Context, tx pgx.Tx, query string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

func deleteBacnet(ctx context.Context, tx pgx.Tx, a access.Actor, draft RowDraft, deletingIDs []string, operation string) (Change, error) {
	var row Row
	var result Change
	storage, err := StorageProject(ctx, tx, a.Tenant, a.Project, draft.ID)
	if err != nil {
		return result, err
	}
	err = tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 FOR UPDATE",
		a.Tenant, storage, draft.ID).Scan(&row.ID, &row.Kind, &row.ParentID, &row.Revision, &row.Values)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, access.ErrDenied
	}
	if err != nil {
		return result, err
	}
	if row.Kind != "bacnet" {
		return result, Invalid{Field: "delete"}
	}
	if row.Revision != draft.ExpectedRevision {
		return result, Conflict{row}
	}
	var inUse bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND parent_id::text=$3 AND kind='bacnet' AND fields->>'softwareReferenceId'=$4 AND NOT (id::text=ANY($5::text[])))",
		a.Tenant, storage, row.ParentID, row.ID, deletingIDs).Scan(&inUse)
	if err != nil {
		return result, err
	}
	if inUse {
		return result, Invalid{Field: "softwareReferenceId"}
	}
	before, err := json.Marshal(row.Values)
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id=$3", a.Tenant, storage, row.ID); err != nil {
		return result, err
	}
	if err = tx.QueryRow(ctx, "SELECT cursor+1 FROM project_streams WHERE tenant_id=$1 AND project_id=$2", a.Tenant, a.Project).Scan(&result.Cursor); err != nil {
		return result, err
	}
	row.Revision++
	row.Values = map[string]string{deletedField: "true"}
	result.Row = row
	return result, record(ctx, tx, a, result, Edit{RowID: row.ID, Field: "@delete", ExpectedRevision: draft.ExpectedRevision, OperationID: operation}, string(before))
}
