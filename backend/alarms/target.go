package alarms

import "encoding/json"

// SchemaID identifies the effective schema. A bare type has no named definition.
func (b Binding) SchemaID() string {
	if b.DefinitionID != "" {
		return b.DefinitionID
	}
	return b.AlarmTypeID
}

func (b Binding) MarshalJSON() ([]byte, error) {
	type wire Binding
	var definition *string
	if b.DefinitionID != "" {
		definition = &b.DefinitionID
	}
	return json.Marshal(struct {
		wire
		Definition *string `json:"definitionId"`
	}{wire(b), definition})
}
