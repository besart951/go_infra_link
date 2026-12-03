package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/besart951/go_infra_link/backend/alarms"
)

// The browser transports rule JSON as text to keep numeric lexemes. The
// catalogue and archives continue to store the original JSON object.
func normalizeValidationJSON(meta *alarms.Metadata) error {
	meta.Fields = slices.Clone(meta.Fields)
	meta.Overrides = slices.Clone(meta.Overrides)
	for i := range meta.Fields {
		field := &meta.Fields[i]
		if err := ruleJSON(&field.Validation, &field.ValidationJSON); err != nil {
			return invalidStructure(fmt.Sprintf("fields.%d.validation", i))
		}
	}
	for i := range meta.Overrides {
		override := &meta.Overrides[i]
		if err := ruleJSON(&override.Validation, &override.ValidationJSON); err != nil {
			return invalidStructure(fmt.Sprintf("overrides.%d.validation", i))
		}
	}
	return nil
}

func ruleJSON(raw *json.RawMessage, input **string) error {
	if *input == nil {
		return nil
	}
	source := json.RawMessage(**input)
	if len(source) > 16384 || !json.Valid(source) {
		return fmt.Errorf("invalid rule JSON")
	}
	*raw, *input = source, nil
	return nil
}

func (s Store) stateForBrowser(ctx context.Context, token, project string) (State, error) {
	state, err := s.State(ctx, token, project)
	if err != nil {
		return state, err
	}
	browserRules(state.Catalog)
	return state, nil
}

func (s Store) companyCatalogForBrowser(ctx context.Context, token, tenant string) (CompanyCatalog, error) {
	out, err := s.CompanyCatalog(ctx, token, tenant)
	if err == nil {
		browserRules(out.Catalog)
	}
	return out, err
}

// browserRules adds the text form of stored rule JSON for the browser.
func browserRules(catalog []Entry) {
	for i := range catalog {
		metadata := &catalog[i].Metadata
		for j := range metadata.Fields {
			field := &metadata.Fields[j]
			if len(field.Validation) != 0 {
				text := string(field.Validation)
				field.ValidationJSON = &text
			}
		}
		for j := range metadata.Overrides {
			override := &metadata.Overrides[j]
			if len(override.Validation) != 0 {
				text := string(override.Validation)
				override.ValidationJSON = &text
			}
		}
	}
}
