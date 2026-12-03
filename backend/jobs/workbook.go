package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/editor"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

var columns = []string{"ID", "Art", "Feldgerät-ID", "Revision", "Kennzeichen", "Name", "Festtext", "Softwaretyp", "Softwarenummer", "System-ID", "Gerätetyp-ID", "Alarm-ID"}
var fields = []string{"designation", "name", "fixedText", "softwareType", "softwareNumber"}

// Version 2 appends optional fields after the legacy identity, version and assignment columns.
var engineeringFields = []struct{ key, label string }{
	{"bmk", "BMK"}, {"number", "Apparatnummer"}, {"systemPartId", "Anlagenteil-ID"}, {"apparatId", "Apparat-ID"},
	{"description", "Beschreibung"}, {"individualText", "Individualtext"}, {"supplier", "Lieferant"}, {"brand", "Marke"}, {"model", "Modell"},
	{"motorValve", "Motor/Ventil"}, {"installationLocation", "Einbauort"}, {"acdc", "Stromart"}, {"size", "Grösse"},
	{"phases", "Phasen"}, {"amperage", "Stromstärke"}, {"power", "Leistung"}, {"rotation", "Drehzahl"},
	{"hardwareType", "Hardwaretyp"}, {"hardwareQuantity", "Hardwareanzahl"}, {"gmsVisible", "GMS-sichtbar"}, {"optional", "Optional"},
	{"softwareReferenceId", "Softwarereferenz-ID"}, {"stateTextId", "Zustandstext-ID"}, {"notificationClassId", "Meldeklassen-ID"}, {"alarm", "Alarmwerte (JSON)"},
}

func workbookColumns(extended bool) []string {
	result := append([]string(nil), columns...)
	if extended {
		for _, field := range engineeringFields {
			result = append(result, field.label)
		}
		result = append(result, "Alarmwerte (Fortsetzung)")
	}
	return result
}

// Excel cells hold at most 32,767 UTF-16 code units. Alarm JSON may occupy
// up to 48 KiB, so keep its remainder in a second ordinary text cell.
func splitAlarm(value string) (string, string) {
	units := 0
	for offset, r := range value {
		units += utf16.RuneLen(r)
		if units > 32767 {
			return value[:offset], value[offset:]
		}
	}
	return value, ""
}

func put(book *excelize.File, sheet string, row int, values []string) error {
	for i, value := range values {
		cell, err := excelize.CoordinatesToCellName(i+1, row)
		if err != nil {
			return err
		}
		if err = book.SetCellStr(sheet, cell, value); err != nil {
			return err
		}
	}
	return nil
}

type bookRow struct {
	row                editor.Row
	system, typ, alarm string
}

// scope selects the export area; an empty list selects the whole project.
const scope = `WITH RECURSIVE area(id) AS (
    SELECT id FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND id::text=ANY($3::text[])
    UNION SELECT f.id FROM project_facilities f JOIN area ON f.parent_id=area.id WHERE f.tenant_id=$1 AND f.project_id=$2)`

// checkNodes accepts buildings and cabinets the project can see.
func checkNodes(ctx context.Context, tx pgx.Tx, a access.Actor, nodes []string) error {
	if len(nodes) > 500 {
		return access.ErrInput
	}
	if len(nodes) == 0 {
		return nil
	}
	var visible int
	if err := tx.QueryRow(ctx, "SELECT count(DISTINCT id) FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND id::text=ANY($3::text[]) AND kind IN ('building','cabinet')", a.Tenant, a.Project, nodes).Scan(&visible); err != nil {
		return err
	}
	if visible != len(nodes) {
		return access.ErrInput
	}
	return nil
}

func projectRows(ctx context.Context, tx pgx.Tx, a access.Actor, nodes ...string) ([]bookRow, error) {
	if nodes == nil {
		nodes = []string{}
	}
	rows, err := tx.Query(ctx, scope+`SELECT r.id::text,r.kind,coalesce(r.parent_id::text,''),r.revision,r.fields,
  coalesce(d.system_id::text,''),'',coalesce(d.alarm_id::text,'')
  FROM (SELECT r.tenant_id,r.project_id,r.id,r.kind,r.parent_id,r.revision,
      CASE WHEN r.kind='device' AND device_designation(r.tenant_id,r.id) IS NOT NULL
        THEN r.fields||jsonb_build_object('designation',device_designation(r.tenant_id,r.id)) ELSE r.fields END AS fields
    FROM project_editor_rows r) r LEFT JOIN project_device_assignments d ON (r.tenant_id,r.project_id,r.id)=(d.tenant_id,d.project_id,d.device_id)
  WHERE r.tenant_id=$1 AND r.project_id=$2 AND (cardinality($3::text[])=0 OR EXISTS(
      SELECT 1 FROM project_device_assignments s WHERE s.tenant_id=r.tenant_id AND s.project_id=r.project_id
        AND s.device_id=coalesce(r.parent_id,r.id) AND s.system_id IN (SELECT id FROM area)))
  ORDER BY r.kind DESC,r.id LIMIT 5001`, a.Tenant, a.Project, nodes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bookRow
	for rows.Next() {
		var r bookRow
		if err = rows.Scan(&r.row.ID, &r.row.Kind, &r.row.ParentID, &r.row.Revision, &r.row.Values, &r.system, &r.typ, &r.alarm); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if len(out) > 5000 {
		return nil, Detail{Code: "invalid_workbook"}
	}
	return out, rows.Err()
}
func exportBook(ctx context.Context, tx pgx.Tx, a access.Actor, nodes []string) ([]byte, error) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetSheetName("Sheet1", "Projekt"); err != nil {
		return nil, err
	}
	if err := put(book, "Projekt", 1, []string{"InfraLink 2", a.Tenant, a.Project}); err != nil {
		return nil, err
	}
	if _, err := book.NewSheet("Geräte"); err != nil {
		return nil, err
	}
	if err := put(book, "Geräte", 1, workbookColumns(true)); err != nil {
		return nil, err
	}
	records, err := projectRows(ctx, tx, a, nodes...)
	if err != nil {
		return nil, err
	}
	for i, rec := range records {
		r := rec.row
		v := []string{r.ID, r.Kind, r.ParentID, strconv.FormatInt(r.Revision, 10)}
		for _, f := range fields {
			v = append(v, r.Values[f])
		}
		v = append(v, rec.system, rec.typ, rec.alarm)
		var remainder string
		for _, field := range engineeringFields {
			value := r.Values[field.key]
			if field.key == "alarm" {
				value, remainder = splitAlarm(value)
			}
			v = append(v, value)
		}
		v = append(v, remainder)
		if err = put(book, "Geräte", i+2, v); err != nil {
			return nil, err
		}
	}
	if _, err = book.NewSheet("Anlagen"); err != nil {
		return nil, err
	}
	if err = put(book, "Anlagen", 1, []string{"ID", "Art", "Name", "Adresse"}); err != nil {
		return nil, err
	}
	if nodes == nil {
		nodes = []string{}
	}
	rows, err := tx.Query(ctx, scope+` SELECT id::text,kind,name,address FROM project_facilities WHERE tenant_id=$1 AND project_id=$2
  AND (cardinality($3::text[])=0 OR id IN (SELECT id FROM area)) ORDER BY kind,name,id LIMIT 5001`, a.Tenant, a.Project, nodes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	i := 2
	for rows.Next() {
		if i > 5001 {
			return nil, Detail{Code: "invalid_workbook"}
		}
		var id, kind, name, ip string
		if err = rows.Scan(&id, &kind, &name, &ip); err != nil {
			return nil, err
		}
		if err = put(book, "Anlagen", i, []string{id, kind, name, ip}); err != nil {
			return nil, err
		}
		i++
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	book.SetActiveSheet(1)
	buf, err := book.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	if buf.Len() > 2<<20 {
		return nil, Detail{Code: "invalid_workbook"}
	}
	return buf.Bytes(), nil
}

// CellChange is one cell an import would change.
type CellChange struct {
	Row         int    `json:"row"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Designation string `json:"designation"`
	Field       string `json:"field"`
	Before      string `json:"before"`
	After       string `json:"after"`
}

// Preview reports what an import would change without keeping it.
type Preview struct {
	Changes []CellChange `json:"changes"`
	Total   int          `json:"total"`
	Error   *Detail      `json:"error,omitempty"`
}

const previewLimit = 500

func importBook(ctx context.Context, tx pgx.Tx, key []byte, a access.Actor, op string, data []byte, preview ...*Preview) error {
	opts := excelize.Options{UnzipSizeLimit: 16 << 20, UnzipXMLSizeLimit: 16 << 20, RawCellValue: true}
	book, err := excelize.OpenReader(bytes.NewReader(data), opts)
	if err != nil {
		return Detail{Code: "invalid_workbook"}
	}
	defer book.Close()
	meta, err := book.GetRows("Projekt", opts)
	if err != nil || len(meta) != 1 || len(meta[0]) != 3 || (meta[0][0] != "InfraLink 1" && meta[0][0] != "InfraLink 2") || meta[0][1] != a.Tenant || meta[0][2] != a.Project {
		return Detail{Code: "invalid_workbook"}
	}
	extended := meta[0][0] == "InfraLink 2"
	headers := workbookColumns(extended)
	it, err := book.Rows("Geräte")
	if err != nil {
		return Detail{Code: "invalid_workbook"}
	}
	defer it.Close()
	if !it.Next() {
		return Detail{Code: "invalid_workbook"}
	}
	header, err := it.Columns(opts)
	if err != nil || strings.Join(header, "\x00") != strings.Join(headers, "\x00") {
		return Detail{Code: "invalid_workbook"}
	}
	records, err := projectRows(ctx, tx, a)
	if err != nil {
		return err
	}
	known := map[string]bookRow{}
	for _, r := range records {
		known[r.row.ID] = r
	}
	seen := map[string]bool{}
	line := 1
	for it.Next() {
		line++
		if line > 5001 {
			return Detail{Code: "invalid_workbook"}
		}
		values, err := it.Columns(opts)
		if err != nil || len(values) > len(headers) {
			return Detail{Code: "invalid_cell", Row: line}
		}
		for len(values) < len(headers) {
			values = append(values, "")
		}
		for i := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, line)
			formula, err := book.GetCellFormula("Geräte", cell)
			if err != nil || formula != "" {
				return Detail{"invalid_cell", line, headers[i]}
			}
		}
		if values[0] == "" {
			// A row without ID is new: devices with an optional SPS system, or
			// BACnet objects below an existing device of the project.
			if err := importNew(ctx, tx, key, a, op, line, headers, values, extended, known, preview...); err != nil {
				return err
			}
			continue
		}
		rec, ok := known[values[0]]
		if !ok || seen[values[0]] {
			return Detail{"invalid_cell", line, columns[0]}
		}
		seen[values[0]] = true
		r := rec.row
		if values[1] != r.Kind || values[2] != r.ParentID {
			return Detail{"invalid_cell", line, columns[2]}
		}
		if values[3] != strconv.FormatInt(r.Revision, 10) {
			return Detail{"stale_revision", line, columns[3]}
		}
		// The former device type column is kept for the file layout and ignored;
		// the apparat is an ordinary device field.
		refs := []string{rec.system, rec.typ, rec.alarm}
		for i, ref := range refs {
			if i != 1 && values[9+i] != ref {
				return Detail{"invalid_cell", line, columns[9+i]}
			}
		}
		editableEnd := len(headers)
		if extended {
			editableEnd--
			values[editableEnd-1] += values[editableEnd]
		}
		for col := 4; col < editableEnd; col++ {
			if col >= 9 && col < 12 {
				continue
			}
			var field string
			if col < 9 {
				field = fields[col-4]
			} else {
				field = engineeringFields[col-12].key
			}
			value := values[col]
			if r.Values[field] == value {
				continue
			}
			if len(preview) > 0 {
				p := preview[0]
				p.Total++
				if len(p.Changes) < previewLimit {
					label := r.Values["designation"]
					if r.Kind == "bacnet" {
						label = r.Values["fixedText"]
					}
					p.Changes = append(p.Changes, CellChange{line, r.ID, r.Kind, label, headers[col], r.Values[field], value})
				}
			}
			change, err := editor.ImportTxHash(ctx, tx, key, a.Project, editor.Edit{RowID: r.ID, Field: field, Value: value, ExpectedRevision: r.Revision, OperationID: fmt.Sprintf("%s:%d:%d", op, line, col)})
			if err != nil {
				var conflict editor.Conflict
				var invalid editor.Invalid
				if errors.As(err, &conflict) {
					return Detail{"stale_revision", line, columns[3]}
				}
				if errors.As(err, &invalid) {
					return Detail{"invalid_cell", line, headers[col]}
				}
				return err
			}
			r = change.Row
		}
	}
	if err = it.Error(); err != nil {
		return Detail{Code: "invalid_workbook"}
	}
	return nil
}

// cellField names the row field behind an editable workbook column.
func cellField(col int) string {
	if col < 9 {
		return fields[col-4]
	}
	return engineeringFields[col-12].key
}

func importNew(ctx context.Context, tx pgx.Tx, key []byte, a access.Actor, op string, line int, headers, values []string, extended bool, known map[string]bookRow, preview ...*Preview) error {
	kind, parent := values[1], values[2]
	switch {
	case kind != "device" && kind != "bacnet":
		return Detail{"invalid_cell", line, columns[1]}
	case values[3] != "" && values[3] != "0":
		return Detail{"invalid_cell", line, columns[3]}
	case kind == "device" && parent != "":
		return Detail{"invalid_cell", line, columns[2]}
	case kind == "bacnet" && (known[parent].row.Kind != "device"):
		return Detail{"invalid_cell", line, columns[2]}
	case kind == "bacnet" && values[9] != "", values[11] != "":
		// New rows take their SPS system on the device; alarms are set in the grid.
		return Detail{"invalid_cell", line, columns[9]}
	}
	editableEnd := len(headers)
	if extended {
		editableEnd--
		values[editableEnd-1] += values[editableEnd]
	}
	row := map[string]string{}
	for col := 4; col < editableEnd; col++ {
		if col >= 9 && col < 12 || values[col] == "" {
			continue
		}
		row[cellField(col)] = values[col]
	}
	if len(preview) > 0 {
		p := preview[0]
		p.Total++
		if len(p.Changes) < previewLimit {
			label := row["designation"]
			if kind == "bacnet" {
				label = row["fixedText"]
			}
			p.Changes = append(p.Changes, CellChange{line, "", kind, label, "Neue Zeile", "", row["name"] + row["fixedText"]})
		}
	}
	_, err := editor.CreateTxHash(ctx, tx, key, a.Project, editor.NewRow{Kind: kind, ParentID: parent, Values: row, SystemID: values[9], OperationID: fmt.Sprintf("%s:%d:new", op, line)})
	var invalid editor.Invalid
	if errors.As(err, &invalid) {
		field := columns[1]
		for col := 4; col < len(headers); col++ {
			if (col < 9 || col >= 12) && col < editableEnd && cellField(col) == invalid.Field {
				field = headers[col]
			}
		}
		if invalid.Field == "systemId" {
			field = columns[9]
		}
		return Detail{"invalid_cell", line, field}
	}
	if errors.Is(err, access.ErrInput) {
		return Detail{"invalid_cell", line, columns[1]}
	}
	return err
}

func handoff(ctx context.Context, tx pgx.Tx, a access.Actor) ([]byte, error) {
	rows, err := tx.Query(ctx, "SELECT name,address FROM project_facilities WHERE tenant_id=$1 AND project_id=$2 AND kind='controller' AND (trim(name)='' OR trim(address)='') ORDER BY name,id LIMIT 5001", a.Tenant, a.Project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	if err = w.Write([]string{"Steuerung", "Fehlende Angabe"}); err != nil {
		return nil, err
	}
	count := 0
	for rows.Next() {
		count++
		if count > 5000 {
			return nil, Detail{Code: "invalid_target"}
		}
		var name, ip string
		if err = rows.Scan(&name, &ip); err != nil {
			return nil, err
		}
		label := "IP-Adresse"
		if name == "" {
			label = "Name"
		}
		if name != "" && strings.ContainsAny(name[:1], "=+-@") {
			name = "'" + name
		}
		if err = w.Write([]string{name, label}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return buf.Bytes(), w.Error()
}
