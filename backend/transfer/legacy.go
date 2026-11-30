package transfer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
)

// LegacyScope distinguishes the owning company from its CLinks application tenant.
type LegacyScope struct {
	Application       string `json:"applicationId"`
	Company           string `json:"tenantId"`
	ApplicationTenant string `json:"applicationTenantId"`
}
type Mapping struct {
	Scope       LegacyScope     `json:"scope"`
	SourceTable string          `json:"sourceTable"`
	SourceKey   string          `json:"sourceKey"`
	TargetTable string          `json:"targetTable"`
	Record      json.RawMessage `json:"record"`
}
type LegacyExport struct {
	Scope  LegacyScope `json:"scope"`
	Target string      `json:"targetTenantId"`
	// SourceCounts counts independent source keys, allowing one key to map to several target rows.
	SourceCounts map[string]int `json:"sourceCounts"`
	Mappings     []Mapping      `json:"mappings"`
}

func NormalizeLegacy(input LegacyExport, expected LegacyScope, target string) (Bundle, error) {
	b := Bundle{Version: archiveVersion, Tenant: target, Tables: map[string][]json.RawMessage{}}
	if input.Target != target || target == "" || input.Scope != expected || expected.Application == "" || input.Scope.Company == "" || input.Scope.ApplicationTenant == "" {
		return b, ErrScope
	}
	for _, t := range tables {
		b.Tables[t.name] = []json.RawMessage{}
	}
	keys := map[string]map[string]bool{}
	for _, m := range input.Mappings {
		if m.Scope != input.Scope || m.SourceKey == "" || m.SourceTable == "" {
			return b, ErrScope
		}
		if _, ok := b.Tables[m.TargetTable]; !ok {
			return b, ErrScope
		}
		if keys[m.SourceTable] == nil {
			keys[m.SourceTable] = map[string]bool{}
		}
		keys[m.SourceTable][m.SourceKey] = true
		canonical, err := canonicalRecord(m.Record)
		if err != nil {
			return b, err
		}
		b.Tables[m.TargetTable] = append(b.Tables[m.TargetTable], canonical)
	}
	counts := map[string]int{}
	for table, ids := range keys {
		counts[table] = len(ids)
	}
	for id, n := range input.SourceCounts {
		if n == 0 {
			counts[id] = 0
		}
	}
	if !reflect.DeepEqual(counts, input.SourceCounts) {
		return b, fmt.Errorf("legacy record count: %w", ErrChanged)
	}
	for _, r := range b.Tables {
		slices.SortFunc(r, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })
	}
	var err error
	b.Digest, err = checksum(b)
	if err != nil {
		return b, err
	}
	return b, b.Validate(target)
}
