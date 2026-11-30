package editor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"

	"github.com/besart951/go_infra_link/backend/alarms"
	"github.com/jackc/pgx/v5"
)

type AlarmFieldError struct{ ID string }

func (e AlarmFieldError) Error() string { return "invalid alarm field" }
func (e AlarmFieldError) Unwrap() error { return Invalid{"alarm"} }

type alarmOrigin int

const (
	manualAlarm alarmOrigin = iota
	importedAlarm
	copiedAlarm
)

func alarmDigest(raw string) string {
	if raw == "" {
		return ""
	}
	hash := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(hash[:])
}
func sameCreateValues(stored, input map[string]string, digest string) bool {
	if digest == "" {
		return maps.Equal(stored, input)
	}
	if alarmDigest(input["alarm"]) != digest {
		return false
	}
	compare := maps.Clone(stored)
	compare["alarm"] = input["alarm"]
	return maps.Equal(compare, input)
}
func storedOrigin(origin string) string {
	switch origin {
	case "default", "user", "import":
		return origin
	}
	return "legacy"
}

func prepareAlarm(ctx context.Context, tx pgx.Tx, tenant, raw, previous string, origin alarmOrigin) (string, error) {
	if raw == "" {
		return "", nil
	}
	invalid := Invalid{Field: "alarm"}
	var next, old alarms.Binding
	if len(raw) > 48<<10 || json.Unmarshal([]byte(raw), &next) != nil || !uuidText(next.DefinitionID) {
		return "", invalid
	}
	if previous != "" && json.Unmarshal([]byte(previous), &old) != nil {
		return "", invalid
	}
	if old.DefinitionID != next.DefinitionID {
		old = alarms.Binding{}
	}
	var revision int64
	var parent string
	var meta alarms.Metadata
	err := tx.QueryRow(ctx, "SELECT revision,coalesce(parent_id::text,''),metadata FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='alarm_definition' FOR SHARE", tenant, next.DefinitionID).Scan(&revision, &parent, &meta)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", invalid
	}
	if err != nil {
		return "", err
	}
	if revision != next.Revision {
		return "", invalid
	}
	fields := meta.EffectiveFields(parent)
	ids := make([]string, 0, len(fields))
	for _, field := range fields {
		ids = append(ids, field.ID)
	}
	rows, err := tx.Query(ctx, "SELECT id::text,coalesce(metadata->>'type','string') FROM planning_catalog WHERE tenant_id=$1 AND kind='alarm_field' AND id::text=ANY($2) FOR SHARE", tenant, ids)
	if err != nil {
		return "", err
	}
	types := map[string]string{}
	var id, typ string
	_, err = pgx.ForEachRow(rows, []any{&id, &typ}, func() error { types[id] = typ; return nil })
	if err != nil {
		return "", err
	}
	for id := range next.Values {
		if _, ok := types[id]; !ok {
			return "", invalid
		}
	}
	edited := map[string]bool{}
	reset := map[string]bool{}
	for _, id := range next.Edited {
		if types[id] == "" || edited[id] {
			return "", invalid
		}
		edited[id] = true
	}
	for _, id := range next.Reset {
		if types[id] == "" || reset[id] || edited[id] {
			return "", invalid
		}
		reset[id] = true
	}
	claimed := next.Sources
	next.Sources = map[string]string{}
	next.Edited = nil
	next.Reset = nil
	if next.Values == nil {
		next.Values = map[string]string{}
	}
	for _, f := range fields {
		kind := types[f.ID]
		if kind == "" {
			return "", invalid
		}
		v, provided := next.Values[f.ID]
		if !provided && f.Required && !meta.Inherit && !reset[f.ID] {
			return "", AlarmFieldError{f.ID}
		}
		prior, existed := old.Values[f.ID]
		source := "default"
		switch {
		case reset[f.ID] || !provided:
			v = f.Default
		case origin == copiedAlarm:
			source = storedOrigin(claimed[f.ID])
			if source == "default" {
				v = f.Default
			}
		case existed && prior == v && !edited[f.ID]:
			source = storedOrigin(old.Sources[f.ID])
			if source == "default" {
				v = f.Default
			}
		case origin == importedAlarm:
			source = "import"
		case edited[f.ID] || v != f.Default:
			source = "user"
		}
		if f.Editable != nil && !*f.Editable {
			if v != f.Default || edited[f.ID] {
				return "", AlarmFieldError{f.ID}
			}
			source = "default"
		}
		rules, err := alarms.ParseRules(kind, f.Validation)
		if err != nil || f.Required && v == "" || !rules.Accepts(kind, v) {
			return "", AlarmFieldError{f.ID}
		}
		next.Values[f.ID] = v
		next.Sources[f.ID] = source
	}
	encoded, err := json.Marshal(next)
	return string(encoded), err
}
