package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type petStatsIn struct {
	Days int `json:"days,omitempty" jsonschema:"how many last days of calls, 1..90, default 30"`
}

func (t tools) addPets(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "pets_stats", Description: "The Pets module's numbers, with no names, phones or descriptions: " +
		"how many pets by kind, owners, codes made here and other services' tags are registered, and the calls about found animals of the " +
		"last days by day (answered, declined, nobody answered; escalated: photos shown in the chats) with the answer rate. Who owns which " +
		"pet is for admins in the panel only. Its settings are read and changed with module_settings_get and module_settings_save (code \"pets\")."},
		handler(t, func(ctx context.Context, _ domain.Actor, in petStatsIn) (domain.PetStats, error) {
			days := in.Days
			if days == 0 {
				days = 30
			}
			if days < 1 || days > 90 {
				return domain.PetStats{}, inputError("days: 1..90")
			}
			return t.d.Pets.Stats(ctx, days)
		}))
}
