package alarms

import (
	"encoding/json"
	"testing"
)

func TestRuleFamiliesAndOverrides(t *testing.T) {
	for _, c := range []struct{ typ, rules, good, bad string }{
		{"number", `{"min":-0.1,"max":1,"step":0.1,"precision":1}`, "0.3", "0.15"},
		{"integer", `{"min":9223372036854775806}`, "9223372036854775807", "9223372036854775805"},
		{"enum", `{"options":["Ein","Aus"],"regex":"^E"}`, "Ein", "Aus"},
		{"string", `{"regex":"^GA-[0-9]+$"}`, "GA-15", "15"},
	} {
		r, e := ParseRules(c.typ, json.RawMessage(c.rules))
		if e != nil || !r.Accepts(c.typ, c.good) || r.Accepts(c.typ, c.bad) {
			t.Fatal(c.typ, e)
		}
	}
	for _, s := range []string{`{"min":1,"min":2}`, `{"unknown":1}`, `{"min":2,"max":1}`, `{"step":0}`, `{"precision":7}`, `{"min":1e9999999}`, `{"options":["a"]}`} {
		if _, e := ParseRules("number", json.RawMessage(s)); e == nil {
			t.Fatal("rule should be invalid", s)
		}
	}
	if _, e := ParseRules("string", json.RawMessage(`{"regex":"["}`)); e == nil {
		t.Fatal("invalid regex accepted")
	}
}

func TestStateMapRejectsRepeatedKeys(t *testing.T) {
	for _, raw := range []string{
		`{"1":"Ein","1":"Aus"}`,
		`{"1":"Ein","\u0031":"Aus"}`,
		`{"01":"Ein"}`,
		`{"16":null}`,
	} {
		if ValueOK("state_map", raw) {
			t.Errorf("accepted invalid state map %s", raw)
		}
	}
	if !ValueOK("state_map", `{"1":"Ein","16":"Aus"}`) {
		t.Fatal("valid state map rejected")
	}
}
