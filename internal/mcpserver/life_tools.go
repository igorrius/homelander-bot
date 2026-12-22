package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type communityLifeIn struct{}

func (t tools) addCommunityLife(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "community_life", Description: "How the community is doing, the numbers of the admin " +
		"Overview's \"Community life\": apartments with registered residents by day and the entrances with the fewest; " +
		"messages in the chats by day and by topic, how many people wrote and how many of those who write are not registered; " +
		"registered cars and calls to their owners; open requests. Counts only: never names, phones, plates or texts. " +
		"A part is null when its module is off or it has nothing to show yet."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ communityLifeIn) (domain.CommunityLife, error) {
			return t.d.Life.Get(ctx, t.d.Life.Reports.Locale(ctx),
				domain.LifeParts{Registration: true, Chats: true, Vehicles: true, Requests: true})
		}))
}
