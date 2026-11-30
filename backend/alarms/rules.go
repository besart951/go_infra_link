package alarms

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var errRules = errors.New("invalid alarm rules")

type Rules struct {
	min, max, step *big.Rat
	precision      *int
	pattern        *regexp.Regexp
	options        map[string]bool
}

func decimal(text string) (*big.Rat, bool) {
	if len(text) == 0 || len(text) > 128 || !json.Valid([]byte(text)) || !(text[0] == '-' || text[0] >= '0' && text[0] <= '9') {
		return nil, false
	}
	if i := strings.IndexAny(text, "Ee"); i >= 0 {
		n, err := strconv.Atoi(text[i+1:])
		if err != nil || n < -324 || n > 308 {
			return nil, false
		}
	}
	n, ok := new(big.Rat).SetString(text)
	return n, ok
}

// ParseRules rejects unknown and repeated keys before PostgreSQL normalises JSON objects.
func ParseRules(kind string, input json.RawMessage) (Rules, error) {
	var r Rules
	if len(input) == 0 {
		return r, nil
	}
	if len(input) > 16384 || !json.Valid(input) {
		return r, errRules
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return r, errRules
	}
	seen := map[string]bool{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, ok := keyToken.(string)
		if err != nil || !ok || seen[key] {
			return r, errRules
		}
		seen[key] = true
		var raw json.RawMessage
		if err = decoder.Decode(&raw); err != nil {
			return r, errRules
		}
		switch key {
		case "min", "max", "step", "precision":
			if kind != "integer" && kind != "duration" && kind != "number" {
				return r, errRules
			}
			if key == "precision" {
				var p *int
				if json.Unmarshal(raw, &p) != nil || p == nil || *p < 0 || *p > 6 {
					return r, errRules
				}
				r.precision = p
				continue
			}
			n, ok := decimal(string(raw))
			if !ok {
				return r, errRules
			}
			switch key {
			case "min":
				r.min = n
			case "max":
				r.max = n
			case "step":
				if n.Sign() <= 0 {
					return r, errRules
				}
				r.step = n
			}
		case "regex":
			var p *string
			if kind != "string" && kind != "enum" || json.Unmarshal(raw, &p) != nil || p == nil || len(*p) > 1024 {
				return r, errRules
			}
			r.pattern, err = regexp.Compile(*p)
			if err != nil {
				return r, errRules
			}
		case "options":
			var values []*string
			if kind != "enum" || json.Unmarshal(raw, &values) != nil || len(values) == 0 || len(values) > 1000 {
				return r, errRules
			}
			r.options = map[string]bool{}
			for _, v := range values {
				if v == nil || r.options[*v] || utf8.RuneCountInString(*v) > 1000 {
					return r, errRules
				}
				r.options[*v] = true
			}
		default:
			return r, errRules
		}
	}
	if r.min != nil && r.max != nil && r.min.Cmp(r.max) > 0 {
		return r, errRules
	}
	return r, nil
}
func (r Rules) Accepts(kind, value string) bool {
	if !ValueOK(kind, value) {
		return false
	}
	if value == "" {
		return true
	}
	if r.pattern != nil && !r.pattern.MatchString(value) || len(r.options) > 0 && !r.options[value] {
		return false
	}
	if r.min == nil && r.max == nil && r.step == nil && r.precision == nil {
		return true
	}
	n, ok := decimal(value)
	if !ok || r.min != nil && n.Cmp(r.min) < 0 || r.max != nil && n.Cmp(r.max) > 0 {
		return false
	}
	if r.step != nil {
		distance := new(big.Rat).Set(n)
		if r.min != nil {
			distance.Sub(distance, r.min)
		}
		if !distance.Quo(distance, r.step).IsInt() {
			return false
		}
	}
	if r.precision != nil {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(*r.precision)), nil)
		return new(big.Rat).Mul(n, new(big.Rat).SetInt(scale)).IsInt()
	}
	return true
}
