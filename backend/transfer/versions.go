package transfer

import "encoding/json"

const archiveVersion = 2

// Additive revisions let already exported bundles retain their original
// verification digest until after validation and before transactional import.
var introduced = map[string]int{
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
	b.Tables = next
	b.Version = archiveVersion
	var err error
	b.Digest, err = checksum(b)
	return b, err
}
