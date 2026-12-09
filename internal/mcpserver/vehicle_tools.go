package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type vehicleStatsIn struct {
	Days int `json:"days,omitempty" jsonschema:"how many last days of calls, 1..90, default 30"`
}

func (t tools) addVehicles(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "vehicles_stats", Description: "The Vehicles module's numbers, with no names, phones or plates: " +
		"how many cars, owners and distinct plates are registered, and the \"call the owner\" calls of the last days by day " +
		"(answered, declined, nobody answered, escalated) with the answer rate. Who owns which car is for admins in the panel only. " +
		"Its settings are read and changed with module_settings_get and module_settings_save (code \"vehicles\")."},
		handler(t, func(ctx context.Context, _ domain.Actor, in vehicleStatsIn) (domain.VehicleStats, error) {
			days := in.Days
			if days == 0 {
				days = 30
			}
			if days < 1 || days > 90 {
				return domain.VehicleStats{}, inputError("days: 1..90")
			}
			return t.d.Vehicles.Stats(ctx, days)
		}))
}
