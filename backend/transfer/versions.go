package transfer

import (
	"bytes"
	"encoding/json"
	"slices"
)

const archiveVersion = 4

// Additive revisions let already exported bundles retain their original
// verification digest until after validation and before transactional import.
var introduced = map[string]int{
	"device_project_overrides": 4, "editor_invalidations": 4,
	"org_teams": 2, "org_team_members": 2, "org_phases": 2, "org_roles": 2, "org_role_rights": 2,
	"project_role_scopes": 2, "project_role_assignments": 2, "organization_audit": 2,
}

func tablesForVersion(version int) []table {
	var result []table
	for _, t := range tables {
		if introduced[t.name] <= version {
			result = append(result, t)
		}
	}
	return result
}
func upgradeBundle(b Bundle) (Bundle, error) {
	if b.Version == archiveVersion {
		return b, nil
	}
	next := make(map[string][]json.RawMessage, len(tables))
	for _, t := range tables {
		if introduced[t.name] > b.Version {
			next[t.name] = []json.RawMessage{}
		} else {
			next[t.name] = b.Tables[t.name]
		}
	}
	if b.Version < 3 {
		defaults := map[string]map[string]json.RawMessage{
			"planning_catalog": {"code": json.RawMessage(`""`), "number_min": json.RawMessage("0"), "number_max": json.RawMessage("0")},
			"facility_nodes":   {"details": json.RawMessage("{}"), "system_type_id": json.RawMessage("null")},
		}
		for table, added := range defaults {
			var rows []json.RawMessage
			for _, raw := range next[table] {
				var row map[string]json.RawMessage
				if err := json.Unmarshal(raw, &row); err != nil {
					return b, err
				}
				for k, v := range added {
					if _, ok := row[k]; !ok {
						row[k] = v
					}
				}
				data, err := json.Marshal(row)
				if err != nil {
					return b, err
				}
				rows = append(rows, data)
			}
			if len(rows) > 0 {
				slices.SortFunc(rows, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })
				next[table] = rows
			}
		}
	}
	if b.Version < 4 {
		overrides, err := preserveDeviceAudience(b)
		if err != nil {
			return b, err
		}
		next["device_project_overrides"] = overrides
	}
	b.Tables = next
	b.Version = archiveVersion
	var err error
	b.Digest, err = checksum(b)
	return b, err
}
