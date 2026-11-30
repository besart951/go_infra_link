package alarms

import (
	"encoding/json"
	"errors"
	"slices"
)

type Override struct {
	ID             string          `json:"fieldId"`
	Required       *bool           `json:"required,omitempty"`
	Default        *string         `json:"defaultValue,omitempty"`
	Unit           *string         `json:"unitId,omitempty"`
	Validation     json.RawMessage `json:"validation,omitempty"`
	ValidationJSON *string         `json:"validationJson,omitempty"`
}

func Resolve(fields []Field, changes []Override) ([]Field, error) {
	result := slices.Clone(fields)
	index := map[string]int{}
	for i, f := range result {
		index[f.ID] = i
	}
	seen := map[string]bool{}
	for _, change := range changes {
		i, ok := index[change.ID]
		if !ok || seen[change.ID] {
			return nil, errors.New("invalid field override")
		}
		seen[change.ID] = true
		f := &result[i]
		if change.Required != nil {
			f.Required = *change.Required
		}
		if change.Default != nil {
			f.Default = *change.Default
		}
		if change.Unit != nil {
			f.Unit = *change.Unit
		}
		if len(change.Validation) > 0 {
			f.Validation = change.Validation
		}
	}
	return result, nil
}
