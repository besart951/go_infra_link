package editor

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

// A project template is immutable. Only fields matching that server-side source
// can retain their previous origin when the client saves a local draft.
func draftAlarmSource(ctx context.Context, tx pgx.Tx, a access.Actor, draft NewDraft) (string, error) {
	ref := draft.Template
	if ref == nil {
		return "", nil
	}
	if draft.Kind != "bacnet" || !uuidText(ref.ID) || ref.Version < 1 || ref.Version > 2147483647 || ref.Index < 0 || ref.Index > 2147483647 {
		return "", Invalid{"alarm"}
	}
	var raw string
	err := tx.QueryRow(ctx, `SELECT coalesce(body->'children'->($5::int)->>'alarm','') FROM template_versions
 WHERE tenant_id=$1 AND project_id=$2 AND template_id=$3 AND version=$4 AND body->'children'->($5::int) IS NOT NULL`, a.Tenant, a.Project, ref.ID, ref.Version, ref.Index).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Invalid{"alarm"}
	}
	return raw, err
}

// Project template JSON can contain additional data, so rewrite only its children.
func refreshTemplateBody(ctx context.Context, tx pgx.Tx, tenant string, raw json.RawMessage) (json.RawMessage, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	var children []map[string]string
	if err := json.Unmarshal(body["children"], &children); err != nil {
		return nil, err
	}
	changed := false
	for _, child := range children {
		if child["alarm"] == "" {
			continue
		}
		binding, err := RefreshTemplateAlarm(ctx, tx, tenant, child["alarm"])
		if err != nil {
			return nil, err
		}
		if binding != child["alarm"] {
			child["alarm"] = binding
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	encoded, err := json.Marshal(children)
	if err != nil {
		return nil, err
	}
	body["children"] = encoded
	return json.Marshal(body)
}

// RefreshTemplateAlarm resolves current defaults on a trusted, persisted project template.
func RefreshTemplateAlarm(ctx context.Context, tx pgx.Tx, tenant, raw string) (string, error) {
	var binding alarms.Binding
	if json.Unmarshal([]byte(raw), &binding) != nil {
		return "", Invalid{Field: "alarm"}
	}
	var metadata alarms.Metadata
	var revision int64
	var parent string
	err := tx.QueryRow(ctx, "SELECT metadata,revision,coalesce(parent_id::text,'') FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='alarm_definition' FOR SHARE", tenant, binding.DefinitionID).Scan(&metadata, &revision, &parent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Invalid{Field: "alarm"}
	}
	if err != nil {
		return "", err
	}
	if binding.Revision == revision {
		return raw, nil
	}
	if binding.Values == nil {
		binding.Values = map[string]string{}
	}
	for _, f := range metadata.EffectiveFields(parent) {
		if _, exists := binding.Values[f.ID]; !exists || binding.Sources[f.ID] == "default" {
			binding.Values[f.ID] = f.Default
			if binding.Sources == nil {
				binding.Sources = map[string]string{}
			}
			binding.Sources[f.ID] = "default"
		}
	}
	binding.Revision = revision
	encoded, err := json.Marshal(binding)
	return string(encoded), err
}
