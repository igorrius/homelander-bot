package domain

import (
	"context"
	"time"
)

// CallDay is one day's calls (UTC), by how they ended.
type CallDay struct {
	Day       string `json:"day"` // YYYY-MM-DD
	Calls     int    `json:"calls"`
	Answered  int    `json:"answered"`
	Declined  int    `json:"declined"`
	Expired   int    `json:"expired"`
	Escalated int    `json:"escalated"`
}

// VehicleStats are the module's numbers, with no names, phones or plates: for MCP and dashboards.
type VehicleStats struct {
	Cars   int `json:"cars"`
	Owners int `json:"owners"` // people with at least one car
	Plates int `json:"plates"` // distinct plates (a shared car counts once)
	// Days are the calls of the last days, oldest first; days without calls are left out.
	Days []CallDay `json:"days"`
	// Calls and Answered sum the days; AnswerRate is Answered / Calls (0 without calls).
	Calls      int     `json:"calls"`
	Answered   int     `json:"answered"`
	AnswerRate float64 `json:"answerRate"`
}

// Stats counts the register and the calls of the last days (1 to 90).
func (s *VehicleService) Stats(ctx context.Context, days int) (VehicleStats, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return VehicleStats{}, err
	}
	days = min(max(days, 1), 90)
	var out VehicleStats
	var err error
	if out.Cars, err = s.R.Vehicles.Count(ctx); err != nil {
		return VehicleStats{}, err
	}
	if out.Owners, out.Plates, err = s.R.Vehicles.Owners(ctx); err != nil {
		return VehicleStats{}, err
	}
	since := s.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	if out.Days, err = s.R.VehicleCalls.Days(ctx, since); err != nil {
		return VehicleStats{}, err
	}
	if out.Days == nil {
		out.Days = []CallDay{}
	}
	for _, d := range out.Days {
		out.Calls += d.Calls
		out.Answered += d.Answered
	}
	if out.Calls > 0 {
		out.AnswerRate = float64(out.Answered) / float64(out.Calls)
	}
	return out, nil
}
