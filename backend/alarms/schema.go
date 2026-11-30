// Package alarms defines the field types shared by catalogue defaults and BACnet alarm values.
package alarms

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Binding struct {
	Sources      map[string]string `json:"sources,omitempty"`
	Edited       []string          `json:"editedFields,omitempty"`
	Reset        []string          `json:"resetFields,omitempty"`
	AlarmTypeID  string            `json:"alarmTypeId,omitempty"`
	DefinitionID string            `json:"definitionId"`
	Revision     int64             `json:"revision"`
	Values       map[string]string `json:"values"`
}

type Field struct {
	MappingID      string          `json:"mappingId,omitempty"`
	Key            string          `json:"key,omitempty"`
	Group          string          `json:"group,omitempty"`
	Editable       *bool           `json:"editable,omitempty"`
	Validation     json.RawMessage `json:"validation,omitempty"`
	ValidationJSON *string         `json:"validationJson,omitempty"`
	ID             string          `json:"fieldId"`
	Required       bool            `json:"required"`
	Default        string          `json:"defaultValue"`
	Unit           string          `json:"unitId"`
}
type StateValue struct {
	Position int    `json:"position"`
	Text     string `json:"text"`
}
type Metadata struct {
	Inherit      bool         `json:"useTypeFields,omitempty"`
	TypeRevision int64        `json:"typeRevision,omitempty"`
	Overrides    []Override   `json:"overrides,omitempty"`
	DefaultUnit  string       `json:"defaultUnitId,omitempty"`
	Reference    *int64       `json:"referenceNumber,omitempty"`
	Values       []StateValue `json:"values,omitempty"`
	Number       *int         `json:"number,omitempty"`
	Category     string       `json:"eventCategory,omitempty"`
	Description  string       `json:"internalDescription,omitempty"`
	Meaning      string       `json:"meaning,omitempty"`
	Abnormal     *int         `json:"normNotNormal,omitempty"`
	Fault        *int         `json:"normError,omitempty"`
	Normal       *int         `json:"normNormal,omitempty"`
	Symbol       string       `json:"symbol,omitempty"`
	Type         string       `json:"type,omitempty"`
	AlarmType    string       `json:"alarmTypeId,omitempty"`
	Fields       []Field      `json:"fields,omitempty"`
}

func (m Metadata) EffectiveFields(legacyParent string) []Field {
	if len(m.Fields) == 0 && legacyParent != "" {
		return []Field{{ID: legacyParent, Required: true}}
	}
	return m.Fields
}

func KnownType(kind string) bool {
	switch kind {
	case "number", "integer", "boolean", "string", "enum", "duration", "state_map", "json":
		return true
	}
	return false
}
func ValueOK(kind, value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 16384 {
		return false
	}
	switch kind {
	case "", "string", "enum":
		return utf8.RuneCountInString(value) <= 250 && strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
	case "number", "duration":
		if !json.Valid([]byte(value)) || strings.TrimSpace(value) != value {
			return false
		}
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && (kind != "duration" || n >= 0)
	case "integer":
		n, e := strconv.ParseInt(value, 10, 64)
		return e == nil && strconv.FormatInt(n, 10) == value
	case "boolean":
		return value == "true" || value == "false"
	case "json":
		return json.Valid([]byte(value)) && strings.TrimSpace(value) != "null"
	case "state_map":
		return stateMapOK(value)
	}
	return false
}

func stateMapOK(value string) bool {
	if !json.Valid([]byte(value)) {
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(value))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return false
	}
	var seen [17]bool
	count := 0
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return false
		}
		index, err := strconv.Atoi(key)
		if err != nil || index < 1 || index > 16 || strconv.Itoa(index) != key || seen[index] {
			return false
		}
		var label *string
		if decoder.Decode(&label) != nil || label == nil || utf8.RuneCountInString(*label) > 250 {
			return false
		}
		seen[index] = true
		count++
	}
	return count > 0
}
