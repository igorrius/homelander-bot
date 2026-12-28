package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// ProposalQRPointRemove is an agent asking to take a place's code away: whatever is printed with it stops working.
const ProposalQRPointRemove = "qr_point.remove"

// QRPointRemovePayload names the point.
type QRPointRemovePayload struct {
	PointID int64 `json:"point_id"`
}

// QRPointRemovePreview is the place that would lose its code and how much it is used.
type QRPointRemovePreview struct {
	PointID int64  `json:"pointId"`
	Title   string `json:"title"`
	Calls   int    `json:"calls"` // rings in the last 30 days
}

// QRPointProposalKinds are the proposals about points.
func QRPointProposalKinds(s *DoorService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalQRPointRemove: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in QRPointRemovePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				ps, err := s.Points(ctx, lang)
				if err != nil {
					return nil, "", err
				}
				for _, p := range ps {
					if p.Point.ID == in.PointID {
						return QRPointRemovePreview{PointID: in.PointID, Title: p.Title, Calls: p.Calls},
							roleSummary(tr, lang, "qr_point_remove", map[string]any{"place": p.Title}, ProposalQRPointRemove+" "+p.Title), nil
					}
				}
				return nil, "", ErrNotFound
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in QRPointRemovePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				if err := s.RemovePoint(ctx, in.PointID, a); err != nil {
					return nil, err
				}
				return map[string]any{"point": in.PointID, "removed": true}, nil
			},
		},
	}
}
