package domain

import (
	"context"
	"io"
	"time"
)

// ActVehiclesExported is an admin downloading the register (details: rows, format).
const ActVehiclesExported = "vehicles.exported"

// ExportRegister writes the register for admins as CSV in lang (uk: semicolons): plate as typed, its normalised
// form, the car's name, the owner, their premises and when the car was added. Phones are not in it. The download
// is audited.
func (s *VehicleService) ExportRegister(ctx context.Context, w io.Writer, lang string, a Actor) error {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return err
	}
	var rows []VehicleRow
	for offset := 0; ; offset += 200 {
		page, total, err := s.R.Vehicles.List(ctx, VehicleQuery{Limit: 200, Offset: offset})
		if err != nil {
			return err
		}
		rows = append(rows, page...)
		if len(page) == 0 || len(rows) >= total {
			break
		}
	}
	lang = csvLang(lang)
	loc := lang
	if s.I18n != nil {
		loc = s.I18n.Pick(lang)
	}
	cw, err := NewCSV(w, lang)
	if err != nil {
		return err
	}
	head := []string{"plate", "plateNorm", "name", "owner", "premises", "added"}
	if s.I18n != nil {
		for i, k := range head {
			head[i] = s.t(loc, "export."+k, nil)
		}
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	premises := map[int64]string{}
	for _, r := range rows {
		prem, ok := premises[r.UserID]
		if !ok && s.I18n != nil {
			if prem, err = s.premisesText(ctx, loc, r.UserID); err != nil {
				return err
			}
			premises[r.UserID] = prem
		}
		owner := r.FirstName
		if r.LastName != "" {
			owner += " " + r.LastName
		}
		if err := cw.Write([]string{r.Plate, r.PlateNorm, r.Name, owner, prem, r.CreatedAt.UTC().Format(time.DateOnly)}); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: ActVehiclesExported,
		Target: "vehicles", Details: a.AuditDetails(map[string]any{"rows": len(rows), "format": "csv"}), IP: a.IP})
}
