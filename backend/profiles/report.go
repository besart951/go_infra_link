package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

var errNotFound = errors.New("profile not found")
var errTooLarge = errors.New("engineering report exceeds row limit")

const reportRows = 25_000

type Choice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision int    `json:"revision"`
}
type Report struct {
	Choices  []Choice  `json:"choices"`
	Profile  Profile   `json:"profile"`
	CanWrite bool      `json:"canWrite"`
	Findings []Finding `json:"findings"`
	Groups   []Group   `json:"groups"`
	Devices  int       `json:"devices"`
	Points   int       `json:"points"`
}
type Finding struct {
	Rule     string `json:"rule"`
	Target   string `json:"target"`
	Detail   string `json:"detail"`
	NodeID   string `json:"nodeId,omitempty"`
	SystemID string `json:"systemId,omitempty"`
	DeviceID string `json:"deviceId,omitempty"`
	PointID  string `json:"pointId,omitempty"`
}
type Group struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Points []Point `json:"points"`
}
type Point struct {
	ID               string `json:"id"`
	Designation      string `json:"designation"`
	Device           string `json:"device"`
	Text             string `json:"text"`
	SoftwareType     string `json:"softwareType"`
	SoftwareNumber   string `json:"softwareNumber"`
	HardwareType     string `json:"hardwareType"`
	HardwareQuantity string `json:"hardwareQuantity"`
	GMSVisible       string `json:"gmsVisible"`
}
type facility struct {
	id, kind, name, address string
	location, subnet        string
}
type equipment struct {
	id, parent, system string
	fields             map[string]string
}
type data struct {
	facilities []facility
	devices    []equipment
	points     map[string][]equipment
	stateTexts map[string]struct{}
}

func (s Store) Report(ctx context.Context, token, project, id string) (Report, error) {
	result := Report{Findings: []Finding{}, Groups: []Group{}}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		actor, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if id == "" {
			id = ETH
		}
		profile, valid := lookup(id)
		if !valid {
			return errNotFound
		}
		result.Profile, result.CanWrite = profile, actor.CanWrite
		for _, item := range library {
			result.Choices = append(result.Choices, Choice{item.ID, item.Name, item.Revision})
		}
		data, err := readData(ctx, tx, actor)
		if err != nil {
			return err
		}
		result.evaluate(data)
		return nil
	})
	return result, err
}

func readData(ctx context.Context, tx pgx.Tx, actor access.Actor) (data, error) {
	out := data{points: map[string][]equipment{}, stateTexts: map[string]struct{}{}}
	rows, err := tx.Query(ctx, `SELECT id::text,kind,name,address,coalesce(details->>'location',''),coalesce(details->>'subnet','')
       FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND kind IN ('controller','system') ORDER BY name,id LIMIT $3`, actor.Tenant, actor.Project, reportRows+1)
	if err != nil {
		return out, err
	}
	out.facilities, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (facility, error) {
		var f facility
		err := row.Scan(&f.id, &f.kind, &f.name, &f.address, &f.location, &f.subnet)
		return f, err
	})
	if err != nil {
		return out, err
	}
	if len(out.facilities) > reportRows {
		return out, errTooLarge
	}

	rows, err = tx.Query(ctx, `SELECT r.id::text,coalesce(r.parent_id::text,''),coalesce(a.system_id::text,''),
       CASE WHEN r.kind='device' THEN jsonb_strip_nulls(jsonb_build_object(
           'designation',to_jsonb(coalesce(device_designation(r.tenant_id,r.id),r.fields->>'designation')),'name',r.fields->'name','power',r.fields->'power',
           'amperage',r.fields->'amperage','acdc',r.fields->'acdc','phases',r.fields->'phases'))
       ELSE jsonb_strip_nulls(jsonb_build_object('fixedText',r.fields->'fixedText','softwareType',r.fields->'softwareType',
           'softwareNumber',r.fields->'softwareNumber','hardwareType',r.fields->'hardwareType','hardwareQuantity',r.fields->'hardwareQuantity',
           'gmsVisible',r.fields->'gmsVisible','stateTextId',r.fields->'stateTextId')) END
       FROM project_editor_rows r
       LEFT JOIN project_device_assignments a ON (a.tenant_id,a.project_id,a.device_id)=(r.tenant_id,r.project_id,r.id)
       WHERE r.tenant_id=$1 AND r.project_id=$2
       ORDER BY r.kind,r.fields->>'designation',r.fields->>'softwareType',r.fields->>'softwareNumber',r.id LIMIT $3`, actor.Tenant, actor.Project, reportRows+1)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		total++
		if total > reportRows {
			return out, errTooLarge
		}
		var device equipment
		var raw json.RawMessage
		if err := rows.Scan(&device.id, &device.parent, &device.system, &raw); err != nil {
			return out, err
		}
		if err := json.Unmarshal(raw, &device.fields); err != nil {
			return out, err
		}
		if device.parent == "" {
			out.devices = append(out.devices, device)
		} else {
			out.points[device.parent] = append(out.points[device.parent], device)
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = tx.Query(ctx, "SELECT id::text FROM planning_catalog WHERE tenant_id=$1 AND kind='state_text' LIMIT $2", actor.Tenant, reportRows+1)
	if err != nil {
		return out, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return out, err
	}
	if len(ids) > reportRows {
		return out, errTooLarge
	}
	for _, id := range ids {
		out.stateTexts[id] = struct{}{}
	}
	return out, nil
}

func (r *Report) evaluate(data data) {
	systems := map[string]int{}
	for _, facility := range data.facilities {
		if facility.kind == "system" {
			systems[facility.id] = len(r.Groups)
			r.Groups = append(r.Groups, Group{facility.id, facility.name, []Point{}})
			continue
		}
		if r.Profile.ID == ETH {
			address, err := netip.ParseAddr(facility.address)
			if err != nil || !address.Is4() || !maskOK(facility.subnet) {
				r.Findings = append(r.Findings, Finding{Rule: "as-address", Target: facility.name,
					Detail: "IPv4-Adresse und zusammenhängende Subnetzmaske im SPS-Controller ergänzen.", NodeID: facility.id})
			}
		}
		if r.Profile.ID == KBOB && strings.TrimSpace(facility.location) == "" {
			r.Findings = append(r.Findings, Finding{Rule: "device-location", Target: facility.name,
				Detail: "Standort gemäss Bauherrenvorgabe erfassen.", NodeID: facility.id})
		}
	}
	unassigned := Group{"unassigned", "Ohne Anlagenzuordnung", []Point{}}
	hasUnassigned := false
	r.Devices = len(data.devices)
	for _, device := range data.devices {
		group := &unassigned
		if i, ok := systems[device.system]; ok {
			group = &r.Groups[i]
		} else {
			hasUnassigned = true
		}
		designation := device.fields["designation"]
		name := device.fields["name"]
		targets := data.points[device.id]
		base := Finding{Target: designation + " · " + name, DeviceID: device.id, SystemID: group.ID}
		if r.Profile.ID == ETH {
			if group.ID == "unassigned" {
				r.add(base, "device-system", "Feldgerät einer Anlage zuordnen.")
			}
			if len(targets) == 0 {
				r.add(base, "device-points", "Datenpunktliste fachlich abgleichen. Für dieses Gerät ist noch kein BACnet-Datenpunkt erfasst.")
			}
		}
		physicalOutput := false
		for _, object := range targets {
			types, quantity := object.fields["hardwareType"], object.fields["hardwareQuantity"]
			point := Point{object.id, designation, name, object.fields["fixedText"], object.fields["softwareType"],
				object.fields["softwareNumber"], types, quantity, object.fields["gmsVisible"]}
			group.Points = append(group.Points, point)
			r.Points++
			location := base
			location.PointID = point.ID
			location.Target = strings.Join([]string{designation, point.Text, point.SoftwareType + " " + point.SoftwareNumber}, " · ")
			if r.Profile.ID == ETH {
				physicalOutput = physicalOutput || types == "AO" || types == "DO"
				count, _ := strconv.Atoi(quantity)
				if (types != "" && count < 1) || (types == "" && count > 0) {
					r.add(location, "io-documentation", "Hardwareart und eingeplante Kanalanzahl aufeinander abstimmen.")
				}
			}
			if r.Profile.ID == KBOB && slices.Contains([]string{"BI", "BV", "MI", "MV"}, point.SoftwareType) {
				if _, ok := data.stateTexts[object.fields["stateTextId"]]; !ok {
					r.add(location, "state-text", "Zustandstext-Katalogeintrag auswählen und die vorgesehenen Texte prüfen.")
				}
			}
		}
		if r.Profile.ID == ETH && physicalOutput {
			power, current, acdc := device.fields["power"], device.fields["amperage"], device.fields["acdc"]
			if acdc == "" || (power == "" && current == "") {
				r.add(base, "electric-documentation", "Stromart sowie Bemessungsstrom oder Leistung anhand der Anschlussunterlagen ergänzen.")
			} else if acdc == "DC" && device.fields["phases"] != "" {
				r.add(base, "electric-documentation", "Phasenangabe und erfasste Stromart DC fachlich abgleichen.")
			}
		}
	}
	if hasUnassigned {
		r.Groups = append(r.Groups, unassigned)
	}
}

func (r *Report) add(f Finding, rule, detail string) {
	f.Rule, f.Detail = rule, detail
	r.Findings = append(r.Findings, f)
}

func maskOK(value string) bool {
	ipv4, err := netip.ParseAddr(value)
	if err != nil || !ipv4.Is4() {
		return false
	}
	mask := ipv4.As4()
	_, bits := net.IPMask(mask[:]).Size()
	return bits == 32
}
