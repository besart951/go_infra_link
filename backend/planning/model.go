// Package planning owns company equipment, project links, catalogues and templates.
package planning

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

var ErrConflict = errors.New("revision_conflict")

type InUse struct{ Count int }

func (InUse) Error() string { return "in_use" }

type Node struct {
	ID         string            `json:"id"`
	Parent     string            `json:"parentId"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Address    string            `json:"address"`
	Revision   int64             `json:"revision"`
	Direct     bool              `json:"direct"`
	Details    *StructureDetails `json:"details,omitempty"`
	SystemType string            `json:"systemTypeId"`
}
type Entry struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Name         string          `json:"name"`
	Parent       string          `json:"parentId"`
	Notification string          `json:"notificationId"`
	Revision     int64           `json:"revision"`
	Code         string          `json:"code"`
	NumberMin    int             `json:"numberMin"`
	NumberMax    int             `json:"numberMax"`
	Metadata     alarms.Metadata `json:"metadata"`
}
type Assignment struct {
	Device   string `json:"deviceId"`
	System   string `json:"systemId"`
	Alarm    string `json:"alarmId"`
	Revision int64  `json:"revision"`
}
type Template struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Version       int    `json:"version"`
	Source        string `json:"sourceId"`
	SourceVersion int    `json:"sourceVersion"`
}

// ProjectInfo carries what the project settings need.
type ProjectInfo struct {
	Name      string `json:"name"`
	Revision  int64  `json:"revision"`
	CanManage bool   `json:"canManage"`
}

type State struct {
	Project     ProjectInfo  `json:"project"`
	DeviceLinks []DeviceLink `json:"deviceLinks"`
	CanManage   bool         `json:"canManageCatalog"`
	Nodes       []Node       `json:"nodes"`
	Catalog     []Entry      `json:"catalog"`
	Assignments []Assignment `json:"assignments"`
	Templates   []Template   `json:"templates"`
}
type Change struct {
	Operation    string            `json:"operationId"`
	Action       string            `json:"action"`
	ID           string            `json:"id"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	Parent       string            `json:"parentId"`
	Address      string            `json:"address"`
	Project      string            `json:"targetProjectId"`
	Revision     int64             `json:"expectedRevision"`
	Notification string            `json:"notificationId"`
	Alarm        string            `json:"alarmId"`
	Details      *StructureDetails `json:"details,omitempty"`
	SystemType   string            `json:"systemTypeId,omitempty"`
	Code         string            `json:"code,omitempty"`
	NumberMin    int               `json:"numberMin,omitempty"`
	NumberMax    int               `json:"numberMax,omitempty"`
	Metadata     *alarms.Metadata  `json:"metadata,omitempty"`
	Entry        string            `json:"entryId,omitempty"`
	Templates    []string          `json:"templateIds,omitempty"`
}
type Result struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}
type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func collect[T any](ctx context.Context, q queryer, stmt string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

const nodeFields = "id::text,coalesce(parent_id::text,''),kind,name,address,revision,direct,nullif(details,'{}'),coalesce(system_type_id::text,'')"
const catFields = "id::text,kind,name,coalesce(parent_id::text,''),coalesce(notification_id::text,''),revision,code,number_min,number_max,metadata"
const assignFields = "device_id::text,coalesce(system_id::text,''),coalesce(alarm_id::text,''),revision"

func (s Store) State(ctx context.Context, token, project string) (State, error) {
	var out State
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		out.CanManage, err = manager(ctx, tx, a)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT name,revision FROM projects WHERE tenant_id=$1 AND id::text=$2", a.Tenant, project).Scan(&out.Project.Name, &out.Project.Revision); err != nil {
			return err
		}
		out.Project.CanManage = a.CanWrite && (a.Role == "owner" || out.CanManage)
		out.CanManage = out.CanManage && a.CanWrite
		out.Nodes, err = collect[Node](ctx, tx, `SELECT f.id::text,coalesce(p.id::text,''),f.kind,f.name,f.address,f.revision,f.direct,nullif(f.details,'{}'),coalesce(f.system_type_id::text,'') FROM project_facilities f LEFT JOIN project_facilities p ON (p.tenant_id,p.project_id,p.id)=(f.tenant_id,f.project_id,f.parent_id) WHERE f.tenant_id=$1 AND f.project_id=$2 ORDER BY f.kind,f.name,f.id`, a.Tenant, project)
		if err != nil {
			return err
		}
		out.Catalog, err = collect[Entry](ctx, tx, "SELECT "+catFields+" FROM planning_catalog WHERE tenant_id=$1 ORDER BY kind,name,id", a.Tenant)
		if err != nil {
			return err
		}
		out.Assignments, err = collect[Assignment](ctx, tx, "SELECT "+assignFields+" FROM project_device_assignments WHERE tenant_id=$1 AND project_id=$2 ORDER BY device_id", a.Tenant, project)
		if err != nil {
			return err
		}
		out.DeviceLinks, err = deviceLinks(ctx, tx, a)
		if err != nil {
			return err
		}
		out.Templates, err = collect[Template](ctx, tx, "SELECT id::text,name,version,coalesce(source_template_id::text,''),coalesce(source_version,0) FROM project_templates WHERE tenant_id=$1 AND project_id=$2 ORDER BY name,id", a.Tenant, project)
		return err
	})
	return out, err
}
func textOK(s string) bool {
	return strings.TrimSpace(s) == s && s != "" && utf8.RuneCountInString(s) <= 160 && !strings.ContainsFunc(s, unicode.IsControl)
}
func addressOK(s string) bool {
	if s == "" {
		return true
	}
	_, err := netip.ParseAddr(s)
	return err == nil
}
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrDenied
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "22P02", "23505", "23514":
			return access.ErrInput
		case "23503":
			return InUse{1}
		}
	}
	return err
}
func lockStructure(ctx context.Context, tx pgx.Tx, tenant string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,3342))", tenant)
	return err
}
func history(ctx context.Context, tx pgx.Tx, a access.Actor, id, kind, action string, revision int64, before, after any) error {
	if kind == "catalog" {
		_, err := tx.Exec(ctx, "INSERT INTO catalog_history(tenant_id,actor_id,entity_id,operation,revision,before_state,after_state) VALUES($1,$2,$3,$4,$5,$6,$7)", a.Tenant, a.Person, id, action, revision, before, after)
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO planning_history(tenant_id,project_id,actor_id,entity_id,kind,operation,revision,before_state,after_state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", a.Tenant, a.Project, a.Person, id, kind, action, revision, before, after)
	return err
}
func (s Store) Change(ctx context.Context, token, project string, c Change) (Result, error) {
	var out Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		resolve := access.Scope
		if c.Action == "project.create" {
			resolve = access.MembershipScope
		}
		a, err := resolve(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}
		if err = lockStructure(ctx, tx, a.Tenant); err != nil {
			return err
		}
		out, err = idempotent(ctx, tx, a, c.Operation, c, func() (Result, error) { return applyChange(ctx, tx, token, a, c) })
		return err
	})
	return out, notFound(err)
}
func applyChange(ctx context.Context, tx pgx.Tx, token string, a access.Actor, c Change) (Result, error) {
	var out Result
	var err error
	switch c.Action {
	case "project.rename", "project.delete":
		out, err = projectSettings(ctx, tx, a, c)
	case "project.create":
		var yes bool
		yes, err = manager(ctx, tx, a)
		if err != nil {
			return out, err
		}
		if !yes {
			return out, access.ErrDenied
		}
		if !textOK(c.Name) {
			return out, access.ErrInput
		}
		if err = tx.QueryRow(ctx, "INSERT INTO projects(tenant_id,id,name) VALUES($1,gen_random_uuid(),$2) RETURNING id::text", a.Tenant, c.Name).Scan(&out.ID); err != nil {
			return out, err
		}
		_, err = tx.Exec(ctx, "INSERT INTO project_members(tenant_id,project_id,person_id,role) VALUES($1,$2,$3,'owner')", a.Tenant, out.ID, a.Person)
		out.Revision = 1
		if err == nil {
			a.Project = out.ID
			err = history(ctx, tx, a, out.ID, "project", c.Action, 1, nil, map[string]string{"name": c.Name})
		}
		// The new project starts with copies of the chosen active object data.
		for _, template := range c.Templates {
			if err != nil {
				break
			}
			var version int
			if err = tx.QueryRow(ctx, "SELECT active_version FROM company_templates WHERE tenant_id=$1 AND id::text=$2", a.Tenant, template).Scan(&version); err != nil {
				return out, notFound(err)
			}
			_, err = importTemplate(ctx, tx, a, TemplateCommand{Action: "import", Template: template, Version: version})
		}
	case "node.create", "node.update", "node.delete", "node.link", "node.unlink":
		if c.Action == "node.create" {
			if c.Kind == "system" && c.SystemType == "" {
				return out, invalidStructure("systemTypeId")
			}
			if c.Details == nil {
				c.Details = &StructureDetails{}
			}
		}
		out, err = nodeChange(ctx, tx, token, a, c)
	case "catalog.create", "catalog.update", "catalog.delete":
		out, err = catalogChange(ctx, tx, a, c)
		if err == nil {
			err = invalidateCompanyEditors(ctx, tx, a.Tenant)
		}
	case "device.assign":
		out, err = assign(ctx, tx, a, c)
	default:
		return out, access.ErrInput
	}
	// A rename or assignment changes what other open tabs show.
	if err == nil && (c.Action == "project.rename" || c.Action == "device.assign") {
		_, err = tx.Exec(ctx, "SELECT invalidate_editor_stream($1,$2)", a.Tenant, a.Project)
	}
	return out, err
}

// projectSettings renames or deletes the project of the actor. Project owners
// and company administrators manage the project itself.
func projectSettings(ctx context.Context, tx pgx.Tx, a access.Actor, c Change) (Result, error) {
	var out Result
	admin, err := manager(ctx, tx, a)
	if err != nil {
		return out, err
	}
	if a.Role != "owner" && !admin {
		return out, access.ErrDenied
	}
	var name string
	var revision int64
	if err = tx.QueryRow(ctx, "SELECT name,revision FROM projects WHERE tenant_id=$1 AND id::text=$2 AND deleted_at IS NULL FOR UPDATE", a.Tenant, a.Project).Scan(&name, &revision); err != nil {
		return out, notFound(err)
	}
	if revision != c.Revision {
		return out, ErrConflict
	}
	before := map[string]any{"name": name}
	if c.Action == "project.rename" {
		if !textOK(c.Name) {
			return out, invalidStructure("name")
		}
		err = tx.QueryRow(ctx, "UPDATE projects SET name=$3,revision=revision+1 WHERE tenant_id=$1 AND id::text=$2 RETURNING id::text,revision", a.Tenant, a.Project, c.Name).Scan(&out.ID, &out.Revision)
		if err != nil {
			return out, err
		}
		return out, history(ctx, tx, a, out.ID, "project", c.Action, out.Revision, before, map[string]any{"name": c.Name})
	}
	err = tx.QueryRow(ctx, "UPDATE projects SET deleted_at=now(),revision=revision+1 WHERE tenant_id=$1 AND id::text=$2 RETURNING id::text,revision", a.Tenant, a.Project).Scan(&out.ID, &out.Revision)
	if err != nil {
		return out, err
	}
	if err = history(ctx, tx, a, out.ID, "project", c.Action, out.Revision, before, nil); err != nil {
		return out, err
	}
	// Open editors reconnect and lose access to the deleted project.
	_, err = tx.Exec(ctx, "SELECT invalidate_editor_stream($1,$2::uuid)", a.Tenant, a.Project)
	return out, err
}
