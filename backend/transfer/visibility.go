package transfer

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Project-owned devices in older archives must not become visible in another
// project merely because two projects used the same cabinet before the upgrade.
func preserveDeviceAudience(b Bundle) ([]json.RawMessage, error) {
	type record struct {
		ID      string `json:"id"`
		Parent  string `json:"parent_id"`
		Project string `json:"project_id"`
		Node    string `json:"node_id"`
		System  string `json:"system_id"`
		Device  string `json:"device_id"`
	}
	decode := func(table string) ([]record, error) {
		var out []record
		for _, raw := range b.Tables[table] {
			var r record
			if err := json.Unmarshal(raw, &r); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	}
	nodes, err := decode("facility_nodes")
	if err != nil {
		return nil, err
	}
	parent := map[string]string{}
	for _, r := range nodes {
		parent[r.ID] = r.Parent
	}
	links, err := decode("facility_links")
	if err != nil {
		return nil, err
	}
	projects := map[string][]string{}
	for _, r := range links {
		projects[r.Node] = append(projects[r.Node], r.Project)
	}
	devices, err := decode("device_assignments")
	if err != nil {
		return nil, err
	}
	rows := []json.RawMessage{}
	for _, r := range devices {
		seenNodes, seenProjects := map[string]bool{}, map[string]bool{r.Project: true}
		for node := r.System; node != ""; node = parent[node] {
			if seenNodes[node] {
				return nil, ErrScope
			}
			seenNodes[node] = true
			for _, project := range projects[node] {
				if seenProjects[project] {
					continue
				}
				seenProjects[project] = true
				raw, err := json.Marshal(map[string]any{"tenant_id": b.Tenant, "project_id": project, "device_id": r.Device, "inherit": false, "direct": false})
				if err != nil {
					return nil, err
				}
				rows = append(rows, raw)
			}
		}
	}
	slices.SortFunc(rows, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })
	return rows, nil
}
