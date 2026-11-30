package profiles

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/besart951/go_infra_link/backend/auth"
	"github.com/jackc/pgx/v5"
)

func (s Store) draftTemplate(ctx context.Context, token, project, profileID, templateID, version string) (Template, error) {
	var result Template
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		actor, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !actor.CanWrite {
			return access.ErrDenied
		}
		profile, exists := lookup(profileID)
		if !exists || version == "" {
			return errNotFound
		}
		for _, template := range profile.Templates {
			if template.ID == templateID && strconv.Itoa(template.Revision) == version {
				result = template
				return nil
			}
		}
		return errNotFound
	})
	return result, err
}

func (s Store) Routes(mux *http.ServeMux, identity *auth.App) {
	mux.HandleFunc("GET /api/projects/{id}/profiles", func(w http.ResponseWriter, r *http.Request) {
		report, err := s.Report(r.Context(), identity.Session(r), r.PathValue("id"), r.URL.Query().Get("profil"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, http.StatusOK, report)
	})
	mux.HandleFunc("GET /api/projects/{id}/profiles/{profile}/points.csv", func(w http.ResponseWriter, r *http.Request) {
		report, err := s.Report(r.Context(), identity.Session(r), r.PathValue("id"), r.PathValue("profile"))
		if err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="infralink-datenpunkte-`+report.Profile.ID+`.csv"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if _, err := io.WriteString(w, "\ufeff"); err != nil {
			return
		}
		_ = writePointCSV(w, report)
	})
	mux.HandleFunc("GET /api/projects/{id}/profiles/{profile}/templates/{template}/{version}", func(w http.ResponseWriter, r *http.Request) {
		template, err := s.draftTemplate(r.Context(), identity.Session(r), r.PathValue("id"), r.PathValue("profile"), r.PathValue("template"), r.PathValue("version"))
		if err != nil {
			failure(w, err)
			return
		}
		auth.JSON(w, http.StatusOK, template)
	})
}

func failure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		auth.JSON(w, http.StatusNotFound, map[string]string{"code": "profile_not_found"})
	case errors.Is(err, errTooLarge):
		auth.JSON(w, http.StatusUnprocessableEntity, map[string]string{"code": "report_too_large"})
	default:
		auth.Failure(w, err)
	}
}

func writePointCSV(w io.Writer, report Report) error {
	c := csv.NewWriter(w)
	c.Comma, c.UseCRLF = ';', true
	if err := c.Write([]string{"Prüfprofil", "Version", "Anlagen-ID", "Anlage", "Kennzeichen", "Feldgerät", "Datenpunkt", "Softwaretyp", "Softwarenummer", "Hardwareart", "Anzahl I/O", "GMS sichtbar"}); err != nil {
		return err
	}
	for _, group := range report.Groups {
		for _, point := range group.Points {
			var visible string
			switch point.GMSVisible {
			case "true":
				visible = "Ja"
			case "false":
				visible = "Nein"
			}
			row := []string{report.Profile.Name, "v" + strconv.Itoa(report.Profile.Revision), group.ID, group.Name,
				point.Designation, point.Device, point.Text, point.SoftwareType, point.SoftwareNumber, point.HardwareType, point.HardwareQuantity, visible}
			for i, cell := range row {
				row[i] = spreadsheetCell(cell)
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
	}
	c.Flush()
	return c.Error()
}

func spreadsheetCell(value string) string {
	trimmed := strings.TrimSpace(value)
	first, _ := utf8.DecodeRuneInString(value)
	normalized, _ := utf8.DecodeRuneInString(trimmed)
	if strings.ContainsRune("\t\r\n", first) || strings.ContainsRune("=+-@＝＋－＠", normalized) {
		return "'" + value
	}
	return value
}
