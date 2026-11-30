package alarms

import "testing"

func TestFieldFormats(t *testing.T) {
	for _, test := range []struct{ kind, good, bad string }{
		{"number", "-2.5", "NaN"}, {"integer", "-9223372036854775808", "9223372036854775808"},
		{"boolean", "false", "no"}, {"string", "Messung", " Messung"}, {"enum", "Dauerbetrieb", "Dauerbetrieb\n"},
		{"duration", "0.5", "-1"}, {"state_map", `{"1":"Ein","16":"Aus"}`, `{"17":"Ein"}`}, {"json", `{"zustand":1}`, "null"},
	} {
		if !KnownType(test.kind) || !ValueOK(test.kind, test.good) || ValueOK(test.kind, test.bad) {
			t.Errorf("invalid result for %s", test.kind)
		}
	}
}
