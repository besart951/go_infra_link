package planning

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

type TemplateCommand struct {
	Action    string `json:"action"`
	Template  string `json:"templateId"`
	Device    string `json:"deviceId"`
	Name      string `json:"name"`
	Version   int    `json:"version"`
	Operation string `json:"operationId"`
}
type templateBody struct {
	Device     map[string]string   `json:"device"`
	ChildIDs   []string            `json:"childIds,omitempty"`
	Children   []map[string]string `json:"children"`
	Assignment *Assignment         `json:"assignment,omitempty"`
}

func idempotent(ctx context.Context, tx pgx.Tx, a access.Actor, key string, command any, perform func() (Result, error)) (Result, error) {
	var out Result
	if len(key) < 16 || len(key) > 64 {
		return out, access.ErrInput
	}
	raw, err := json.Marshal(command)
	if err != nil {
		return out, err
	}
	var same bool
	err = tx.QueryRow(ctx, "SELECT command=$5::jsonb,result FROM planning_commands WHERE tenant_id=$1 AND project_id=$2 AND actor_id=$3 AND operation_id=$4", a.Tenant, a.Project, a.Person, key, raw).Scan(&same, &out)
	if err == nil {
		if !same {
			return Result{}, ErrConflict
		}
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out, err = perform()
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO planning_commands VALUES($1,$2,$3,$4,$5,$6)", a.Tenant, a.Project, a.Person, key, raw, out)
	return out, err
}
func (s Store) Template(ctx context.Context, token, project string, c TemplateCommand) (Result, error) {
	var result Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}
		if err = lockStructure(ctx, tx, a.Tenant); err != nil {
			return err
		}
		result, err = idempotent(ctx, tx, a, c.Operation, c, func() (Result, error) {
			if c.Action == "import" {
				return importTemplate(ctx, tx, a, c)
			}
			if !textOK(c.Name) {
				return Result{}, access.ErrInput
			}
			switch c.Action {
			case "capture":
				return capture(ctx, tx, a, c)
			case "apply":
				return applyTemplate(ctx, tx, token, a, c)
			default:
				return Result{}, access.ErrInput
			}
		})
		if err != nil {
			return err
		}
		// Other open tabs of the project reload templates on the next cursor.
		_, err = tx.Exec(ctx, "SELECT invalidate_editor_stream($1,$2)", a.Tenant, a.Project)
		return err
	})
	return result, notFound(err)
}
func capture(ctx context.Context, tx pgx.Tx, a access.Actor, c TemplateCommand) (Result, error) {
	var out Result
	var body templateBody
	// Serialize with editor changes before reading the device and child rows.
	var cursor int64
	if err := tx.QueryRow(ctx, "SELECT cursor FROM project_streams WHERE tenant_id=$1 AND project_id=$2 FOR SHARE", a.Tenant, a.Project).Scan(&cursor); err != nil {
		return out, err
	}
	err := tx.QueryRow(ctx, "SELECT fields FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND kind='device'", a.Tenant, a.Project, c.Device).Scan(&body.Device)
	if err != nil {
		return out, notFound(err)
	}
	objects, err := captureObjects(ctx, tx, a.Tenant, a.Project, c.Device)
	if err != nil {
		return out, err
	}
	for _, object := range objects {
		body.ChildIDs = append(body.ChildIDs, object.ID)
		body.Children = append(body.Children, object.Fields)
	}
	assigned, err := collect[Assignment](ctx, tx, "SELECT "+assignFields+" FROM project_device_assignments WHERE tenant_id=$1 AND project_id=$2 AND device_id=$3", a.Tenant, a.Project, c.Device)
	if err != nil {
		return out, err
	}
	if len(assigned) > 0 {
		body.Assignment = &assigned[0]
	}
	if c.Template == "" {
		if c.Version != 0 {
			return out, ErrConflict
		}
		err = tx.QueryRow(ctx, "INSERT INTO project_templates(tenant_id,project_id,name,version) VALUES($1,$2,$3,1) RETURNING id::text,version", a.Tenant, a.Project, c.Name).Scan(&out.ID, &out.Revision)
	} else {
		err = tx.QueryRow(ctx, "UPDATE project_templates SET name=$5,version=version+1 WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND version=$4 RETURNING id::text,version", a.Tenant, a.Project, c.Template, c.Version, c.Name).Scan(&out.ID, &out.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrConflict
		}
	}
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO template_versions VALUES($1,$2,$3,$4,$5)", a.Tenant, a.Project, out.ID, out.Revision, body)
	if err == nil {
		err = history(ctx, tx, a, out.ID, "template", "template.capture", out.Revision, map[string]int{"version": c.Version}, map[string]any{"version": out.Revision, "name": c.Name})
	}
	return out, err
}
func applyTemplate(ctx context.Context, tx pgx.Tx, token string, a access.Actor, c TemplateCommand) (Result, error) {
	var out Result
	var body templateBody
	err := tx.QueryRow(ctx, "SELECT body FROM template_versions WHERE tenant_id=$1 AND project_id=$2 AND template_id::text=$3 AND version=$4", a.Tenant, a.Project, c.Template, c.Version).Scan(&body)
	if err != nil {
		return out, notFound(err)
	}
	body.Device["designation"] = c.Name
	delete(body.Device, "number")
	device, err := editor.CreateTx(ctx, tx, token, a.Project, editor.NewRow{Kind: "device", Values: body.Device, OperationID: c.Operation + ":device"})
	if err != nil {
		return out, err
	}
	if err := instantiateObjects(ctx, tx, access.Digest(token), a.Tenant, a.Project, device.Row.ID, c.Operation, body.ChildIDs, body.Children); err != nil {
		return out, err
	}
	if v := body.Assignment; v != nil {
		if _, err = assign(ctx, tx, a, Change{Action: "device.assign", ID: device.Row.ID, Parent: v.System, Alarm: v.Alarm}); err != nil {
			return out, err
		}
	}
	if _, err = tx.Exec(ctx, "INSERT INTO template_origins VALUES($1,$2,$3,$4,$5)", a.Tenant, a.Project, device.Row.ID, c.Template, c.Version); err != nil {
		return out, err
	}
	return Result{device.Row.ID, device.Row.Revision}, nil
}
