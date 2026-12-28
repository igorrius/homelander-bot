package mcpserver

import (
	"context"
	_ "embed"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

//go:embed sign_guide.md
var signGuide string

const signGuideURI = "homelander://guide/sign"

type (
	pointActionIn struct {
		Module string `json:"module" jsonschema:"the module's code"`
		Action string `json:"action" jsonschema:"one of its actions (manifest actions[].name)"`
		Opens  bool   `json:"opens,omitempty" jsonschema:"true: it lets a visitor in; residents get it as a button on a ring from this place"`
	}
	pointActionOut struct {
		pointActionIn
		Label     map[string]string `json:"label,omitempty"`
		Available bool              `json:"available" jsonschema:"false: no running module offers it now"`
	}
	offeredActionOut struct {
		Module string            `json:"module"`
		Action string            `json:"action"`
		Label  map[string]string `json:"label"`
	}
	doorStatsIn struct {
		Days int `json:"days,omitempty" jsonschema:"how many last days, 1..30, default 30 (rings are kept no longer)"`
	}
	pointOut struct {
		ID      int64            `json:"id"`
		Kind    string           `json:"kind" jsonschema:"entrance, house or community (a place with a name of its own, such as a gate)"`
		Title   string           `json:"title"`
		Link    string           `json:"link" jsonschema:"what its QR code carries"`
		QRSVG   string           `json:"qr_svg,omitempty" jsonschema:"the bare code as an SVG picture, 80 mm with its empty edge"`
		Calls   int              `json:"calls" jsonschema:"rings in the last 30 days"`
		Rings   bool             `json:"rings" jsonschema:"a visitor may ring a flat here"`
		Actions []pointActionOut `json:"actions" jsonschema:"what people who may do it are offered when they scan the code"`
	}
	freePlaceOut struct {
		EntranceID int64  `json:"entrance_id,omitempty"`
		HouseID    int64  `json:"house_id,omitempty"`
		Title      string `json:"title"`
	}
	pointListIn struct {
		QR bool `json:"qr,omitempty" jsonschema:"true: add each code as a bare SVG picture"`
	}
	pointListOut struct {
		Points  []pointOut         `json:"points"`
		Free    []freePlaceOut     `json:"free" jsonschema:"entrances and houses without a code"`
		Offered []offeredActionOut `json:"offered_actions" jsonschema:"actions of the running modules that a place may get"`
	}
	pointSaveIn struct {
		ID         int64            `json:"id,omitempty" jsonschema:"omit to create a point; with it, omitted fields stay"`
		EntranceID int64            `json:"entrance_id,omitempty"`
		HouseID    int64            `json:"house_id,omitempty"`
		Name       string           `json:"name,omitempty" jsonschema:"for a place that is neither an entrance nor a house, up to 60 characters: \"Gate on Main Street\""`
		Rings      *bool            `json:"rings,omitempty" jsonschema:"a visitor may ring a flat; default true. false for a barrier or a gate that only opens (it then needs at least one action)"`
		Actions    *[]pointActionIn `json:"actions,omitempty" jsonschema:"modules' actions at this place, up to 8; replaces the whole list"`
	}
	doorIDOut struct {
		ID int64 `json:"id"`
	}
	pointRemoveIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin"`
	}
	pointRemoveOut struct {
		Proposal proposalRef `json:"proposal"`
	}
	signOut struct {
		Key      string `json:"key" jsonschema:"names the design: a shipped one's key, or own-<id>"`
		ID       int64  `json:"id,omitempty" jsonschema:"only of the community's own designs"`
		Name     string `json:"name"`
		Kind     string `json:"kind" jsonschema:"entrance or flat"`
		HouseID  int64  `json:"house_id,omitempty" jsonschema:"absent: for every house"`
		Enabled  bool   `json:"enabled"`
		SVG      string `json:"svg,omitempty"`
		AdminURL string `json:"admin_url,omitempty"`
	}
	signListOut struct {
		Templates []signOut `json:"templates"`
	}
	signGetIn struct {
		Key  string `json:"key" jsonschema:"from sign_template_list"`
		Kind string `json:"kind,omitempty" jsonschema:"entrance (default) or flat: a shipped design has one file of each"`
	}
	signSaveIn struct {
		ID      int64   `json:"id,omitempty" jsonschema:"omit to create a design; with it, omitted fields stay"`
		Name    *string `json:"name,omitempty" jsonschema:"what people choose it by, up to 60 characters"`
		Kind    *string `json:"kind,omitempty" jsonschema:"entrance or flat"`
		HouseID *int64  `json:"house_id,omitempty" jsonschema:"the only house it is for; 0 = every house"`
		Enabled *bool   `json:"enabled,omitempty" jsonschema:"offered to print; default true"`
		SVG     *string `json:"svg,omitempty" jsonschema:"the template, see sign_guide"`
	}
	signDeleteIn struct {
		ID int64 `json:"id"`
	}
)

// use is what the point is to do: now with the given fields changed.
func (in pointSaveIn) use(now domain.PointUse) domain.PointUse {
	set(&now.Rings, in.Rings)
	if in.Actions != nil {
		now.Actions = make([]domain.PointAction, 0, len(*in.Actions))
		for _, x := range *in.Actions {
			now.Actions = append(now.Actions, domain.PointAction(x))
		}
	}
	return now
}

func (t tools) addDoorbell(s *mcp.Server) {
	d := t.d.Doors
	url := strings.TrimRight(t.d.PublicURL, "/") + "/admin/modules/doorbell"
	loc := func(ctx context.Context) string { return d.I18n.Pick(d.DefaultLocale(ctx)) }
	toOut := func(x domain.SignTemplate, svg bool) signOut {
		out := signOut{Key: x.Key(), ID: x.ID, Name: x.Name, Kind: x.Kind, HouseID: x.HouseID, Enabled: x.Enabled}
		if svg {
			out.SVG = x.SVG
		}
		return out
	}
	mcp.AddTool(s, &mcp.Tool{Name: "doorbell_stats", Description: "The Doorbell module's numbers: how many rings of flats were made in the last days, " +
		"how they ended, and how many flats have a code of their own. Never who visited whom: nobody but the flat's residents sees that. " +
		"Its settings are read and changed with module_settings_get and module_settings_save (code \"doorbell\")."},
		handler(t, func(ctx context.Context, _ domain.Actor, in doorStatsIn) (domain.DoorOverview, error) {
			if in.Days == 0 {
				in.Days = 30
			}
			if in.Days < 1 || in.Days > 30 {
				return domain.DoorOverview{}, inputError("days: 1..30")
			}
			return d.Stats(ctx, in.Days)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "doorbell_point_list", Description: "The places with a printed QR code: what each does (rings flats, offers modules' actions such as opening a gate), entrances, houses and places with a name " +
		"of their own (a gate), and the entrances and houses that have none yet. With qr: true, each code as a bare SVG picture. Flats' own codes are not listed: they are their residents'."},
		handler(t, func(ctx context.Context, _ domain.Actor, in pointListIn) (pointListOut, error) {
			out := pointListOut{Points: []pointOut{}, Free: []freePlaceOut{}, Offered: []offeredActionOut{}}
			ps, err := d.Points(ctx, loc(ctx))
			if err != nil {
				return out, err
			}
			for _, p := range ps {
				o := pointOut{ID: p.Point.ID, Kind: p.Point.Kind, Title: p.Title, Link: p.Link, Calls: p.Calls, Rings: p.Point.Rings, Actions: []pointActionOut{}}
				for _, x := range p.Actions {
					o.Actions = append(o.Actions, pointActionOut{pointActionIn(x.PointAction), x.Label, x.Available})
				}
				if in.QR {
					if o.QRSVG, err = domain.QRSVG(p.Link); err != nil {
						return out, err
					}
				}
				out.Points = append(out.Points, o)
			}
			offered, err := d.OfferedActions(ctx)
			if err != nil {
				return out, err
			}
			for _, x := range offered {
				out.Offered = append(out.Offered, offeredActionOut{x.Module, x.Name, x.Label})
			}
			free, err := d.FreePlaces(ctx, loc(ctx))
			for _, f := range free {
				out.Free = append(out.Free, freePlaceOut(f))
			}
			return out, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "doorbell_point_save", Description: "Gives a place a QR code to print: an entrance (entrance_id), a house (house_id) or a place with a name of its own (name). " +
		"With id, changes what is given: the name of a place of the last kind, rings, actions. " +
		"Actions come from modules (doorbell_point_list, offered_actions) and give nobody a right: whoever scans the code is offered those they may use by the module's permission or a guest pass, " +
		"and a guest whose phone the pass names needs no link. An admin prints the sign in the panel."},
		handler(t, func(ctx context.Context, a domain.Actor, in pointSaveIn) (doorIDOut, error) {
			if in.ID != 0 {
				if in.EntranceID != 0 || in.HouseID != 0 {
					return doorIDOut{}, inputError("a point stays where it is: with id, give name, rings or actions")
				}
				return doorIDOut{ID: in.ID}, d.ChangePoint(ctx, in.ID, in.Name, in.use, a)
			}
			use := in.use(domain.PointUse{Rings: true})
			p, err := d.CreatePoint(ctx, domain.PointInput{EntranceID: in.EntranceID, HouseID: in.HouseID, Name: in.Name, Use: &use}, a)
			return doorIDOut{ID: p.ID}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "doorbell_point_remove", Description: "Ask to take a place's QR code away. Nothing changes yet: everything printed with it would stop working for good " +
		"(a new code would be another one), so it is a proposal an admin applies in the panel; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in pointRemoveIn) (pointRemoveOut, error) {
			p, err := t.propose(ctx, domain.ProposalQRPointRemove, domain.QRPointTarget(in.ID), domain.QRPointRemovePayload{PointID: in.ID}, in.Note, a)
			return pointRemoveOut{Proposal: p}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "sign_guide", Description: "How to design a printed sign with a QR code for a house's entrances or for flats' doors: the SVG template's format, its placeholders and rules. Read it before sign_template_save."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: signGuide}}}, nil, nil
		})
	s.AddResource(&mcp.Resource{URI: signGuideURI, Name: "sign-guide", Title: "How to design a printed sign", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: signGuideURI, MIMEType: "text/markdown", Text: signGuide}}}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "sign_template_list", Description: "The designs of printed signs: the community's own and the shipped ones (without their SVG)."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ struct{}) (signListOut, error) {
			ts, err := d.SignTemplates(ctx, loc(ctx))
			out := signListOut{Templates: make([]signOut, 0, len(ts))}
			for _, x := range ts {
				out.Templates = append(out.Templates, toOut(x, false))
			}
			return out, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "sign_template_get", Description: "One design with its SVG template: to change it, or a shipped one to start from."},
		handler(t, func(ctx context.Context, _ domain.Actor, in signGetIn) (signOut, error) {
			ts, err := d.SignTemplates(ctx, loc(ctx))
			if err != nil {
				return signOut{}, err
			}
			if in.Kind == "" {
				in.Kind = domain.SignEntrance
			}
			for _, x := range ts {
				if x.Key() == in.Key && (x.ID != 0 || x.Kind == in.Kind) {
					return toOut(x, true), nil
				}
			}
			return signOut{}, domain.ErrNotFound
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "sign_template_save", Description: "Creates or changes a design of the community's own (read sign_guide first), for one house or for all. " +
		"It is checked, and offered to print at once unless enabled is false. Signs already printed do not change."},
		handler(t, func(ctx context.Context, a domain.Actor, in signSaveIn) (signOut, error) {
			x := domain.SignTemplate{Enabled: true}
			if in.ID != 0 {
				ts, err := d.SignTemplates(ctx, loc(ctx))
				if err != nil {
					return signOut{}, err
				}
				found := false
				for _, y := range ts {
					if y.ID == in.ID {
						x, found = y, true
					}
				}
				if !found {
					return signOut{}, domain.ErrNotFound
				}
			}
			set(&x.Name, in.Name)
			set(&x.Kind, in.Kind)
			set(&x.HouseID, in.HouseID)
			set(&x.Enabled, in.Enabled)
			set(&x.SVG, in.SVG)
			x, err := d.SaveSignTemplate(ctx, x, a)
			if err != nil {
				return signOut{}, err
			}
			out := toOut(x, false)
			out.AdminURL = url + "?tab=designs&design=" + strconv.FormatInt(x.ID, 10)
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "sign_template_delete", Description: "Deletes a design of the community's own; signs already printed keep working. To only stop offering it, save it with enabled: false."},
		handler(t, func(ctx context.Context, a domain.Actor, in signDeleteIn) (doorIDOut, error) {
			return doorIDOut(in), d.RemoveSignTemplate(ctx, in.ID, a)
		}))
}

func set[T any](dst, v *T) {
	if v != nil {
		*dst = *v
	}
}
