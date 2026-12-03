package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

const templateObjectLimit = 200

// CompanyTemplate is one object data entry of the company.
type CompanyTemplate struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	ApparatIDs    []string          `json:"apparatIds"`
	ActiveVersion int               `json:"activeVersion"`
	Revision      int64             `json:"revision"`
	Usage         int               `json:"usage"`
	Versions      []TemplateVersion `json:"versions"`
}

type TemplateVersion struct {
	Version int       `json:"version"`
	Actor   string    `json:"actor"`
	At      time.Time `json:"createdAt"`
}

type CompanyTemplates struct {
	CanManage bool              `json:"canManage"`
	Templates []CompanyTemplate `json:"templates"`
}

// TemplateBody is the device and its BACnet objects without project data.
type TemplateBody struct {
	Device   map[string]string   `json:"device"`
	ChildIDs []string            `json:"childIds,omitempty"`
	Children []map[string]string `json:"children"`
}

type CompanyTemplateCommand struct {
	Operation  string        `json:"operationId"`
	Action     string        `json:"action"`
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	ApparatIDs []string      `json:"apparatIds"`
	Revision   int64         `json:"expectedRevision"`
	Version    int           `json:"version"`
	Body       *TemplateBody `json:"body,omitempty"`
	Project    string        `json:"projectId,omitempty"`
	Device     string        `json:"deviceId,omitempty"`
}

func (s Store) CompanyTemplates(ctx context.Context, token, tenant string) (CompanyTemplates, error) {
	var out CompanyTemplates
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		if out.CanManage, err = manager(ctx, tx, a); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT t.id::text,t.name,ARRAY(SELECT unnest(t.apparat_ids)::text),t.active_version,t.revision,
   (SELECT count(*) FROM project_templates p WHERE p.tenant_id=t.tenant_id AND p.source_template_id=t.id),
   coalesce((SELECT jsonb_agg(jsonb_build_object('version',v.version,'actor',i.email,'createdAt',v.created_at) ORDER BY v.version DESC)
     FROM company_template_versions v JOIN identities i ON i.id=v.actor_id WHERE (v.tenant_id,v.template_id)=(t.tenant_id,t.id)),'[]')
   FROM company_templates t WHERE t.tenant_id=$1 ORDER BY lower(t.name),t.id`, a.Tenant)
		if err != nil {
			return err
		}
		out.Templates, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (CompanyTemplate, error) {
			var t CompanyTemplate
			var versions []byte
			if err := row.Scan(&t.ID, &t.Name, &t.ApparatIDs, &t.ActiveVersion, &t.Revision, &t.Usage, &versions); err != nil {
				return t, err
			}
			return t, json.Unmarshal(versions, &t.Versions)
		})
		return err
	})
	if out.Templates == nil {
		out.Templates = []CompanyTemplate{}
	}
	return out, err
}

func (s Store) CompanyTemplateBody(ctx context.Context, token, tenant, id string, version int) (json.RawMessage, error) {
	var body json.RawMessage
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT body FROM company_template_versions WHERE tenant_id=$1 AND template_id::text=$2 AND version=$3", a.Tenant, id, version).Scan(&body)
	})
	return body, notFound(err)
}

// CompanyTemplateChange applies an object data command. Company
// administrators maintain object data, as they maintain the catalogues.
func (s Store) CompanyTemplateChange(ctx context.Context, token, tenant string, c CompanyTemplateCommand) (Result, error) {
	var out Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.TenantScope(ctx, tx, token, tenant)
		if err != nil {
			return err
		}
		admin, err := manager(ctx, tx, a)
		if err != nil {
			return err
		}
		if !admin {
			return access.ErrDenied
		}
		if err = lockStructure(ctx, tx, a.Tenant); err != nil {
			return err
		}
		out, err = companyIdempotent(ctx, tx, a, c.Operation, c, func() (Result, error) {
			return templateCommand(ctx, tx, token, a, c)
		})
		return err
	})
	return out, notFound(err)
}

func templateCommand(ctx context.Context, tx pgx.Tx, token string, a access.Actor, c CompanyTemplateCommand) (Result, error) {
	var out Result
	switch c.Action {
	case "template.create", "template.capture":
		if !textOK(c.Name) {
			return out, invalidStructure("name")
		}
		body := c.Body
		if c.Action == "template.capture" {
			captured, err := captureCompanyBody(ctx, tx, token, a, c.Project, c.Device)
			if err != nil {
				return out, err
			}
			body = &captured
		}
		if err := checkTemplate(ctx, tx, a.Tenant, c.ApparatIDs, body); err != nil {
			return out, err
		}
		err := tx.QueryRow(ctx, "INSERT INTO company_templates(tenant_id,name,apparat_ids,active_version) VALUES($1,$2,$3::text[]::uuid[],1) RETURNING id::text,revision", a.Tenant, c.Name, nonNil(c.ApparatIDs)).Scan(&out.ID, &out.Revision)
		if err != nil {
			return out, duplicateName(err)
		}
		_, err = tx.Exec(ctx, "INSERT INTO company_template_versions(tenant_id,template_id,version,body,actor_id) VALUES($1,$2,1,$3,$4)", a.Tenant, out.ID, body, a.Person)
		return out, err
	case "template.save":
		if !textOK(c.Name) {
			return out, invalidStructure("name")
		}
		if err := checkTemplate(ctx, tx, a.Tenant, c.ApparatIDs, c.Body); err != nil {
			return out, err
		}
		var version int
		err := tx.QueryRow(ctx, `UPDATE company_templates SET name=$4,apparat_ids=$5::text[]::uuid[],revision=revision+1,
   active_version=(SELECT max(version)+1 FROM company_template_versions v WHERE (v.tenant_id,v.template_id)=(company_templates.tenant_id,company_templates.id))
   WHERE tenant_id=$1 AND id::text=$2 AND revision=$3 RETURNING id::text,revision,active_version`, a.Tenant, c.ID, c.Revision, c.Name, nonNil(c.ApparatIDs)).Scan(&out.ID, &out.Revision, &version)
		if err == pgx.ErrNoRows {
			return out, templateConflict(ctx, tx, a.Tenant, c.ID)
		}
		if err != nil {
			return out, duplicateName(err)
		}
		_, err = tx.Exec(ctx, "INSERT INTO company_template_versions(tenant_id,template_id,version,body,actor_id) VALUES($1,$2,$3,$4,$5)", a.Tenant, out.ID, version, c.Body, a.Person)
		return out, err
	case "template.activate":
		err := tx.QueryRow(ctx, `UPDATE company_templates SET active_version=$4,revision=revision+1
   WHERE tenant_id=$1 AND id::text=$2 AND revision=$3 AND EXISTS(SELECT 1 FROM company_template_versions v WHERE v.tenant_id=$1 AND v.template_id::text=$2 AND v.version=$4)
   RETURNING id::text,revision`, a.Tenant, c.ID, c.Revision, c.Version).Scan(&out.ID, &out.Revision)
		if err == pgx.ErrNoRows {
			return out, templateConflict(ctx, tx, a.Tenant, c.ID)
		}
		return out, err
	case "template.delete":
		var used int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM project_templates WHERE tenant_id=$1 AND source_template_id::text=$2", a.Tenant, c.ID).Scan(&used); err != nil {
			return out, err
		}
		if used > 0 {
			return out, InUse{used}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM company_templates WHERE tenant_id=$1 AND id::text=$2 AND revision=$3", a.Tenant, c.ID, c.Revision)
		if err != nil {
			return out, err
		}
		if tag.RowsAffected() != 1 {
			return out, templateConflict(ctx, tx, a.Tenant, c.ID)
		}
		return Result{c.ID, c.Revision + 1}, nil
	}
	return out, access.ErrInput
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

func duplicateName(err error) error {
	if e := notFound(err); e == access.ErrInput {
		return invalidStructure("name")
	}
	return err
}

func templateConflict(ctx context.Context, tx pgx.Tx, tenant, id string) error {
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM company_templates WHERE tenant_id=$1 AND id::text=$2)", tenant, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return access.ErrDenied
	}
	return ErrConflict
}

// checkTemplate validates the apparats and the field values of a template body.
func checkTemplate(ctx context.Context, tx pgx.Tx, tenant string, apparats []string, body *TemplateBody) error {
	if body == nil || body.Device == nil || len(body.Children) > templateObjectLimit {
		return invalidStructure("body")
	}
	for _, id := range apparats {
		if err := catalogKind(ctx, tx, tenant, id, "device_type"); err != nil || id == "" {
			return invalidStructure("apparatIds")
		}
	}
	device := map[string]string{}
	for field, value := range body.Device {
		if field != "designation" && field != "number" {
			device[field] = value
		}
	}
	body.Device = device
	if err := editor.ValidValues("device", device); err != nil {
		return err
	}
	if len(body.ChildIDs) != 0 && len(body.ChildIDs) != len(body.Children) {
		return invalidStructure("childIds")
	}
	seen := map[string]bool{}
	for _, id := range body.ChildIDs {
		if id == "" || len(id) > 64 || seen[id] {
			return invalidStructure("childIds")
		}
		seen[id] = true
	}
	for _, child := range body.Children {
		if err := editor.ValidValues("bacnet", child); err != nil {
			return err
		}
	}
	return nil
}

// captureCompanyBody copies a device and its objects from a project the
// caller can read. Project-only data such as the SPS system is not copied.
func captureCompanyBody(ctx context.Context, tx pgx.Tx, token string, a access.Actor, project, device string) (TemplateBody, error) {
	var body TemplateBody
	p, err := access.Scope(ctx, tx, token, project)
	if err != nil {
		return body, err
	}
	if p.Tenant != a.Tenant {
		return body, access.ErrDenied
	}
	if err = tx.QueryRow(ctx, "SELECT fields FROM project_editor_rows WHERE tenant_id=$1 AND project_id=$2 AND id::text=$3 AND kind='device'", a.Tenant, project, device).Scan(&body.Device); err != nil {
		return body, notFound(err)
	}
	objects, err := captureObjects(ctx, tx, a.Tenant, project, device)
	if err != nil {
		return body, err
	}
	body.Children = []map[string]string{}
	for _, object := range objects {
		body.ChildIDs = append(body.ChildIDs, object.ID)
		body.Children = append(body.Children, object.Fields)
	}
	return body, nil
}

// importTemplate copies a company template version into the project object
// templates, or adds that version to the project template copied earlier.
func importTemplate(ctx context.Context, tx pgx.Tx, a access.Actor, c TemplateCommand) (Result, error) {
	var out Result
	var name string
	var body json.RawMessage
	err := tx.QueryRow(ctx, `SELECT t.name,v.body FROM company_templates t JOIN company_template_versions v ON (v.tenant_id,v.template_id)=(t.tenant_id,t.id)
   WHERE t.tenant_id=$1 AND t.id::text=$2 AND v.version=$3`, a.Tenant, c.Template, c.Version).Scan(&name, &body)
	if err != nil {
		return out, notFound(err)
	}
	err = tx.QueryRow(ctx, `UPDATE project_templates SET version=version+1,source_version=$4,name=$5
   WHERE tenant_id=$1 AND project_id=$2 AND source_template_id::text=$3 RETURNING id::text,version`, a.Tenant, a.Project, c.Template, c.Version, name).Scan(&out.ID, &out.Revision)
	if err == pgx.ErrNoRows {
		err = tx.QueryRow(ctx, `INSERT INTO project_templates(tenant_id,project_id,name,version,source_template_id,source_version)
   VALUES($1,$2,$3,1,$4::uuid,$5) RETURNING id::text,version`, a.Tenant, a.Project, name, c.Template, c.Version).Scan(&out.ID, &out.Revision)
	}
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO template_versions VALUES($1,$2,$3,$4,$5)", a.Tenant, a.Project, out.ID, out.Revision, body); err != nil {
		return out, err
	}
	return out, history(ctx, tx, a, out.ID, "template", "template.import", out.Revision, nil, map[string]any{"version": out.Revision, "name": name, "source": c.Template, "sourceVersion": c.Version})
}

func (s Store) TemplateRoutes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/templates", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.CompanyTemplates(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"))
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, value)
	})
	mux.HandleFunc("GET /api/templates/{id}/versions/{version}", func(w http.ResponseWriter, r *http.Request) {
		var version int
		if _, err := fmt.Sscan(r.PathValue("version"), &version); err != nil || version < 1 {
			fail(w, access.ErrInput)
			return
		}
		body, err := s.CompanyTemplateBody(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"), r.PathValue("id"), version)
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, body)
	})
	mux.HandleFunc("POST /api/templates", identity.Mutation(func(w http.ResponseWriter, r *http.Request) {
		var req CompanyTemplateCommand
		if err := auth.Decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		result, err := s.CompanyTemplateChange(r.Context(), identity.Session(r), r.URL.Query().Get("tenant"), req)
		if err != nil {
			fail(w, err)
			return
		}
		auth.JSON(w, 200, result)
	}))
}
