package planning

import (
	"context"
	"math"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
)

type StructureDetails struct {
	Code          string `json:"code,omitempty"`
	BuildingGroup int    `json:"buildingGroup,omitempty"`
	Number        string `json:"number,omitempty"`
	GADevice      string `json:"gaDevice,omitempty"`
	Description   string `json:"description,omitempty"`
	Location      string `json:"location,omitempty"`
	Subnet        string `json:"subnet,omitempty"`
	Gateway       string `json:"gateway,omitempty"`
	VLAN          string `json:"vlan,omitempty"`
	DocumentName  string `json:"documentName,omitempty"`
}

var (
	buildingCode = regexp.MustCompile("^[A-Z0-9]{4}$")
	gaCode       = regexp.MustCompile("^[A-Z]{3}$")
	typeCode     = regexp.MustCompile("^[A-Z0-9_-]{1,24}$")
)

func invalidStructure(field string) error { return editor.Invalid{Field: field} }

// invalidBecause names why a value failed, so the form can say "bereits vergeben" or "ausserhalb des Bereichs".
func invalidBecause(field, reason string) error { return editor.Invalid{Field: field, Reason: reason} }

func structureJSON(details *StructureDetails) any {
	if details == nil {
		return nil
	}
	return details
}

func structureText(value string, max int) bool {
	return utf8.RuneCountInString(value) <= max && !strings.ContainsFunc(value, unicode.IsControl)
}

func optionalIPv4(value string) bool {
	address, err := netip.ParseAddr(value)
	return value == "" || err == nil && address.Is4()
}

// normalSubnet accepts a dotted mask or a prefix length ("24" or "/24") and stores the mask.
func normalSubnet(value string) (string, bool) {
	if value == "" {
		return "", true
	}
	if prefix, err := strconv.Atoi(strings.TrimPrefix(value, "/")); err == nil {
		if prefix < 0 || prefix > 32 {
			return "", false
		}
		return net.IP(net.CIDRMask(prefix, 32)).String(), true
	}
	ip := net.ParseIP(value).To4()
	if ip == nil {
		return "", false
	}
	_, bits := net.IPMask(ip).Size()
	return value, bits == 32
}

func prepareStructure(ctx context.Context, tx pgx.Tx, tenant, kind, id string, c *Change) error {
	if c.Details == nil && c.SystemType == "" {
		// Structures imported or created before the typed form have no metadata.
		return nil
	}
	if c.Details == nil {
		return invalidStructure("number")
	}
	d := *c.Details
	normalized := StructureDetails{}
	if kind != "system" && c.SystemType != "" {
		return invalidStructure("systemTypeId")
	}
	switch kind {
	case "building":
		d.Code = strings.ToUpper(strings.TrimSpace(d.Code))
		if !buildingCode.MatchString(d.Code) {
			return invalidStructure("code")
		}
		if d.BuildingGroup < 1 || d.BuildingGroup > math.MaxInt32 {
			return invalidStructure("buildingGroup")
		}
		if !structureText(d.Description, 250) {
			return invalidStructure("description")
		}
		normalized = StructureDetails{Code: d.Code, BuildingGroup: d.BuildingGroup, Description: d.Description}
		var used bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM facility_nodes WHERE tenant_id=$1 AND kind='building' AND id::text<>$2 AND details->>'code'=$3 AND details->>'buildingGroup'=$4)", tenant, id, d.Code, strconv.Itoa(d.BuildingGroup)).Scan(&used); err != nil {
			return err
		}
		if used {
			return invalidBecause("code", "duplicate")
		}
	case "cabinet":
		d.Number = strings.TrimSpace(d.Number)
		if !structureText(d.Number, 11) {
			return invalidStructure("number")
		}
		used, err := siblingValues(ctx, tx, tenant, c.Parent, kind, id, "", "number")
		if err != nil {
			return err
		}
		if d.Number == "" {
			d.Number = firstNumber(used, 1, 99_999_999_999)
		}
		if _, duplicate := used[d.Number]; duplicate || d.Number == "" {
			return invalidBecause("number", "duplicate")
		}
		normalized = StructureDetails{Number: d.Number}
	case "controller":
		d.GADevice = strings.ToUpper(strings.TrimSpace(d.GADevice))
		if d.GADevice != "" && !gaCode.MatchString(d.GADevice) {
			return invalidStructure("gaDevice")
		}
		if !structureText(d.Description, 250) {
			return invalidStructure("description")
		}
		if !structureText(d.Location, 250) {
			return invalidStructure("location")
		}
		if !optionalIPv4(c.Address) {
			return invalidStructure("address")
		}
		subnet, ok := normalSubnet(d.Subnet)
		if !ok {
			return invalidStructure("subnet")
		}
		d.Subnet = subnet
		if !optionalIPv4(d.Gateway) {
			return invalidStructure("gateway")
		}
		if d.VLAN != "" {
			vlan, err := strconv.Atoi(d.VLAN)
			if err != nil || vlan < 1 || vlan > 4094 {
				return invalidStructure("vlan")
			}
			d.VLAN = strconv.Itoa(vlan)
		}
		used, err := siblingValues(ctx, tx, tenant, c.Parent, kind, id, "", "gaDevice")
		if err != nil {
			return err
		}
		if d.GADevice == "" {
			d.GADevice = firstGA(used)
		}
		if _, duplicate := used[d.GADevice]; duplicate || d.GADevice == "" {
			return invalidBecause("gaDevice", "duplicate")
		}
		// One address per VLAN in the company, as in the original InfraLink. An unchanged
		// address and VLAN pass, so a controller with a duplicate from older data stays editable.
		if c.Address != "" {
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM facility_nodes WHERE tenant_id=$1 AND kind='controller' AND id::text<>$2 AND address=$3 AND coalesce(details->>'vlan','')=$4)
   AND NOT EXISTS(SELECT 1 FROM facility_nodes WHERE tenant_id=$1 AND id::text=$2 AND address=$3 AND coalesce(details->>'vlan','')=$4)`, tenant, id, c.Address, d.VLAN).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return invalidBecause("address", "duplicate")
			}
		}
		normalized = StructureDetails{GADevice: d.GADevice, Description: d.Description, Location: d.Location, Subnet: d.Subnet, Gateway: d.Gateway, VLAN: d.VLAN}
	case "system":
		if c.SystemType == "" {
			return invalidStructure("systemTypeId")
		}
		if !structureText(d.DocumentName, 250) {
			return invalidStructure("documentName")
		}
		var lo, hi int64
		if err := tx.QueryRow(ctx, "SELECT number_min,number_max FROM planning_catalog WHERE tenant_id=$1 AND id::text=$2 AND kind='system_type'", tenant, c.SystemType).Scan(&lo, &hi); err != nil {
			if err == pgx.ErrNoRows {
				return invalidStructure("systemTypeId")
			}
			return err
		}
		used, err := siblingValues(ctx, tx, tenant, c.Parent, kind, id, c.SystemType, "number")
		if err != nil {
			return err
		}
		if d.Number == "" {
			d.Number = firstNumber(used, lo, hi)
		} else {
			number, err := strconv.ParseInt(d.Number, 10, 32)
			if err != nil || number < lo || number > hi {
				return invalidBecause("number", "range")
			}
			d.Number = strconv.FormatInt(number, 10)
		}
		if _, duplicate := used[d.Number]; duplicate || d.Number == "" {
			return invalidBecause("number", "duplicate")
		}
		normalized = StructureDetails{Number: d.Number, DocumentName: d.DocumentName}
	}
	if d != normalized {
		return invalidStructure("details")
	}
	c.Details = &d
	return nil
}

func siblingValues(ctx context.Context, tx pgx.Tx, tenant, parent, kind, excluded, systemType, field string) (map[string]struct{}, error) {
	rows, err := tx.Query(ctx, `SELECT details->>($6::text) FROM facility_nodes WHERE tenant_id=$1 AND parent_id=$2 AND kind=$3 AND id::text<>$4
    AND coalesce(system_type_id::text,'')=$5 AND details ? ($6::text)`, tenant, parent, kind, excluded, systemType, field)
	if err != nil {
		return nil, err
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	used := make(map[string]struct{}, len(values))
	for _, value := range values {
		used[value] = struct{}{}
	}
	return used, nil
}

func firstNumber(used map[string]struct{}, min, max int64) string {
	for number := min; number <= max; number++ {
		value := strconv.FormatInt(number, 10)
		if _, found := used[value]; !found {
			return value
		}
	}
	return ""
}

func firstGA(used map[string]struct{}) string {
	for i := 0; i < 26*26*26; i++ {
		value := string([]byte{'A' + byte(i%26), 'A' + byte(i/26%26), 'A' + byte(i/(26*26))})
		if _, found := used[value]; !found {
			return value
		}
	}
	return ""
}
