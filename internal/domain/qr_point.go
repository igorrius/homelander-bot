package domain

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"rsc.io/qr"
)

// QR points: places of the community that carry a printed code. A point says only where it is; the housing stock says
// everything else about the place. Its code rings flats and offers modules' actions (door_actions.go).

// Kinds of points: where the printed code hangs.
const (
	PointEntrance  = "entrance"
	PointHouse     = "house"
	PointCommunity = "community" // a gate of several houses, say; it has a name of its own
	PointPremise   = "premise"   // a flat's own door
)

const maxPointName = 60

// QRPoint is a place with a code.
type QRPoint struct {
	ID         int64
	Code       string
	Kind       string
	EntranceID *int64
	HouseID    *int64
	PremiseID  *int64
	Name       string // only of a community's point
	PointUse
	CreatedAt time.Time
}

// QRPointRepo stores points. A place has at most one; the community may have many.
type QRPointRepo interface {
	Create(ctx context.Context, p *QRPoint) error
	Get(ctx context.Context, id int64) (QRPoint, error)
	ByCode(ctx context.Context, code string) (QRPoint, error)
	ByPremise(ctx context.Context, premiseID int64) (QRPoint, error)
	// Shared returns every point but the flats' own.
	Shared(ctx context.Context) ([]QRPoint, error)
	// CountPremise counts the flats' own points.
	CountPremise(ctx context.Context) (int, error)
	Update(ctx context.Context, p QRPoint) error
	Delete(ctx context.Context, id int64) error
}

// QRPointTarget is the audit target of a point.
func QRPointTarget(id int64) string { return "qr_point:" + strconv.FormatInt(id, 10) }

// Audit actions of points.
const (
	ActPointCreated  = "doorbell.point_created"
	ActPointReplaced = "doorbell.point_replaced"
	ActPointRenamed  = "doorbell.point_renamed"
	ActPointRemoved  = "doorbell.point_removed"
)

// PointInput says where a new point is: one of the ids, or a name for a point of the whole community.
type PointInput struct {
	EntranceID int64
	HouseID    int64
	Name       string
	Use        *PointUse // nil: rings only
}

// PointView is a point as those who manage it see it.
type PointView struct {
	Point   QRPoint
	Title   string // "House 1, entrance 2"
	Link    string
	Calls   int // rings in the last 30 days
	Actions []PointActionView
}

// SignPlace is what a sign may say about its place.
type SignPlace struct {
	Kind    string // a template's kind: SignEntrance or SignFlat
	HouseID int64  // 0: no one house
	Word    string // "Entrance", "Section", "Apartment", or the whole name when it has no number
	Number  string
	House   string
}

// QRLink is what a point's code carries.
func (s *DoorService) QRLink(p QRPoint) string {
	return strings.TrimRight(s.PublicURL, "/") + VehicleQRPath + p.Code
}

// Points returns the points everyone passes: entrances, houses and the community's, with their rings.
func (s *DoorService) Points(ctx context.Context, loc string) ([]PointView, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return nil, err
	}
	ps, err := s.R.QRPoints.Shared(ctx)
	if err != nil {
		return nil, err
	}
	calls, err := s.R.DoorCalls.CountByPoint(ctx, s.Now().Add(-DoorCallKeep))
	if err != nil {
		return nil, err
	}
	offered, err := s.OfferedActions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PointView, 0, len(ps))
	for _, p := range ps {
		title, err := s.pointTitle(ctx, loc, p, true)
		if err != nil {
			return nil, err
		}
		out = append(out, PointView{Point: p, Title: title, Link: s.QRLink(p), Calls: calls[p.ID], Actions: p.ActionsOf(offered)})
	}
	slices.SortStableFunc(out, func(a, b PointView) int { return strings.Compare(a.Title, b.Title) })
	return out, nil
}

// CreatePoint gives an entrance, a house or the community a code; a place that has one is ErrConflict.
func (s *DoorService) CreatePoint(ctx context.Context, in PointInput, a Actor) (QRPoint, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return QRPoint{}, err
	}
	p := QRPoint{Name: strings.Join(strings.Fields(in.Name), " "), PointUse: PointUse{Rings: true}}
	if in.Use != nil {
		offered, err := s.OfferedActions(ctx)
		if err != nil {
			return QRPoint{}, err
		}
		if err := checkUse(*in.Use, nil, offered); err != nil {
			return QRPoint{}, err
		}
		p.PointUse = *in.Use
	}
	switch {
	case in.EntranceID != 0 && in.HouseID == 0:
		if _, err := s.R.Entrances.Get(ctx, in.EntranceID); err != nil {
			return QRPoint{}, err
		}
		p.Kind, p.EntranceID, p.Name = PointEntrance, &in.EntranceID, ""
	case in.HouseID != 0 && in.EntranceID == 0:
		if _, err := s.R.Houses.Get(ctx, in.HouseID); err != nil {
			return QRPoint{}, err
		}
		p.Kind, p.HouseID, p.Name = PointHouse, &in.HouseID, ""
	case in.HouseID == 0:
		if err := checkPointName(p.Name); err != nil {
			return QRPoint{}, err
		}
		p.Kind = PointCommunity
	default:
		return QRPoint{}, &ValidationError{Fields: map[string]string{"houseId": "invalid"}}
	}
	return s.createPoint(ctx, p, a)
}

func checkPointName(name string) error {
	v := validation{}
	if name == "" {
		v.add("name", "required")
	}
	if utf8.RuneCountInString(name) > maxPointName {
		v.add("name", "too_long")
	}
	return v.err()
}

func (s *DoorService) createPoint(ctx context.Context, p QRPoint, a Actor) (QRPoint, error) {
	code, err := newQRCode()
	if err != nil {
		return QRPoint{}, err
	}
	p.Code, p.CreatedAt = code, s.Now()
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.QRPoints.Create(ctx, &p); err != nil {
			return err
		}
		return s.auditPoint(ctx, a, ActPointCreated, p)
	})
	return p, err
}

func (s *DoorService) auditPoint(ctx context.Context, a Actor, action string, p QRPoint) error {
	d := map[string]any{"kind": p.Kind}
	for k, v := range map[string]*int64{"entrance_id": p.EntranceID, "house_id": p.HouseID, "premise_id": p.PremiseID} {
		if v != nil {
			d[k] = *v
		}
	}
	if p.Name != "" {
		d["name"] = p.Name
	}
	if action == ActPointChanged {
		names := make([]string, 0, len(p.Actions))
		for _, x := range p.Actions {
			names = append(names, x.Module+"."+x.Action)
		}
		d["rings"], d["actions"] = p.Rings, names
	}
	return s.audit(ctx, a, action, QRPointTarget(p.ID), d)
}

// changePoint changes a shared point (a flat's own is its residents' matter and is not found here).
func (s *DoorService) changePoint(ctx context.Context, id int64, action string, a Actor, change func(ctx context.Context, p *QRPoint) error) (QRPoint, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return QRPoint{}, err
	}
	var p QRPoint
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.R.QRPoints.Get(ctx, id); err != nil {
			return err
		}
		if p.Kind == PointPremise {
			return ErrNotFound
		}
		if err := change(ctx, &p); err != nil {
			return err
		}
		return s.auditPoint(ctx, a, action, p)
	})
	return p, err
}

func (s *DoorService) replaceCode(ctx context.Context, p *QRPoint) error {
	var err error
	if p.Code, err = newQRCode(); err != nil {
		return err
	}
	return s.R.QRPoints.Update(ctx, *p)
}

// ReplacePoint gives a point a new code: everything printed with the old one stops working.
func (s *DoorService) ReplacePoint(ctx context.Context, id int64, a Actor) (QRPoint, error) {
	return s.changePoint(ctx, id, ActPointReplaced, a, s.replaceCode)
}

// RenamePoint renames a point of the whole community; the others are named by the housing stock.
func (s *DoorService) RenamePoint(ctx context.Context, id int64, name string, a Actor) (QRPoint, error) {
	name = strings.Join(strings.Fields(name), " ")
	if err := checkPointName(name); err != nil {
		return QRPoint{}, err
	}
	return s.changePoint(ctx, id, ActPointRenamed, a, func(ctx context.Context, p *QRPoint) error {
		if p.Kind != PointCommunity {
			return &ValidationError{Fields: map[string]string{"name": "invalid"}}
		}
		p.Name = name
		return s.R.QRPoints.Update(ctx, *p)
	})
}

// RemovePoint takes a point's code away.
func (s *DoorService) RemovePoint(ctx context.Context, id int64, a Actor) error {
	_, err := s.changePoint(ctx, id, ActPointRemoved, a, func(ctx context.Context, p *QRPoint) error {
		return s.R.QRPoints.Delete(ctx, p.ID)
	})
	return err
}

// livesIn is the premise when the person is a resident of it and it can have a doorbell; ErrNotFound otherwise.
func (s *DoorService) livesIn(ctx context.Context, userID, premiseID int64) (Premise, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return Premise{}, err
	}
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return Premise{}, err
	}
	if !u.Resident() || !slices.ContainsFunc(rs, func(r Residency) bool { return r.PremiseID == premiseID && hasDoorbell(r.PremiseType) }) {
		return Premise{}, ErrNotFound
	}
	return s.R.Premises.Get(ctx, premiseID)
}

// MakeFlatPoint gives a resident's own flat a code, or the one it has; replace makes a new one.
func (s *DoorService) MakeFlatPoint(ctx context.Context, userID, premiseID int64, replace bool, a Actor) (QRPoint, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return QRPoint{}, err
	}
	if _, err := s.livesIn(ctx, userID, premiseID); err != nil {
		return QRPoint{}, err
	}
	p, err := s.R.QRPoints.ByPremise(ctx, premiseID)
	switch {
	case errors.Is(err, ErrNotFound):
		return s.createPoint(ctx, QRPoint{Kind: PointPremise, PremiseID: &premiseID, PointUse: PointUse{Rings: true}}, a)
	case err != nil || !replace:
		return p, err
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.replaceCode(ctx, &p); err != nil {
			return err
		}
		return s.auditPoint(ctx, a, ActPointReplaced, p)
	})
	return p, err
}

// RemoveFlatPoint takes the code of a resident's own flat away.
func (s *DoorService) RemoveFlatPoint(ctx context.Context, userID, premiseID int64, a Actor) error {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return err
	}
	if _, err := s.livesIn(ctx, userID, premiseID); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.QRPoints.ByPremise(ctx, premiseID)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if err := s.R.QRPoints.Delete(ctx, p.ID); err != nil {
			return err
		}
		return s.auditPoint(ctx, a, ActPointRemoved, p)
	})
}

// pointByCode is the point a code belongs to while it works: the module is on and its house is not archived.
// ErrNotFound otherwise, whatever the reason.
func (s *DoorService) pointByCode(ctx context.Context, code string) (QRPoint, error) {
	if on, err := s.Modules.Enabled(ctx, DoorbellCode); err != nil {
		return QRPoint{}, err
	} else if !on {
		return QRPoint{}, ErrNotFound
	}
	p, err := s.R.QRPoints.ByCode(ctx, code)
	if err != nil {
		return QRPoint{}, err
	}
	return s.works(ctx, p)
}

// works returns the point unless its house is archived.
func (s *DoorService) works(ctx context.Context, p QRPoint) (QRPoint, error) {
	houseID, err := s.pointHouse(ctx, p)
	if err != nil || houseID == 0 {
		return p, err
	}
	h, err := s.R.Houses.Get(ctx, houseID)
	if err == nil && h.Archived {
		return QRPoint{}, ErrNotFound
	}
	return p, err
}

// pointHouse is the house a point is in; 0 for one of the community.
func (s *DoorService) pointHouse(ctx context.Context, p QRPoint) (int64, error) {
	switch {
	case p.HouseID != nil:
		return *p.HouseID, nil
	case p.EntranceID != nil:
		e, err := s.R.Entrances.Get(ctx, *p.EntranceID)
		return e.HouseID, err
	case p.PremiseID != nil:
		x, err := s.R.Premises.Get(ctx, *p.PremiseID)
		return x.HouseID, err
	}
	return 0, nil
}

// QRBotLink is the bot's link for a code that works, the place it is at and whether flats can be rung there;
// ErrNotFound for any other.
func (s *DoorService) QRBotLink(ctx context.Context, botURL, code, loc string) (link, place string, rings bool, err error) {
	p, err := s.pointByCode(ctx, code)
	if err != nil {
		return "", "", false, err
	}
	if place, err = s.pointTitle(ctx, loc, p, false); err != nil {
		return "", "", false, err
	}
	return strings.TrimRight(botURL, "/") + "?start=" + DoorStartPrefix + code, place, p.Rings, nil
}

// inHouse names something in a house: "House 1, entrance 2"; the house is left out when it is the only one, unless full.
func (s *DoorService) inHouse(ctx context.Context, loc string, houseID int64, label string, full bool) (string, error) {
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return "", err
	}
	if houseID == 0 || len(hs) < 2 && !full {
		return upperFirst(label), nil
	}
	name, err := houseName(ctx, s.R, s.I18n, loc, houseID)
	return name + ", " + label, err
}

// pointTitle names a point's place.
func (s *DoorService) pointTitle(ctx context.Context, loc string, p QRPoint, full bool) (string, error) {
	switch p.Kind {
	case PointEntrance:
		e, err := s.R.Entrances.Get(ctx, *p.EntranceID)
		if err != nil {
			return "", err
		}
		return s.inHouse(ctx, loc, e.HouseID, EntranceLabel(s.I18n, loc, e.Number, e.Name), full)
	case PointHouse:
		return houseName(ctx, s.R, s.I18n, loc, *p.HouseID)
	case PointPremise:
		return s.premiseTitle(ctx, loc, *p.PremiseID)
	}
	return p.Name, nil
}

// premiseTitle names a flat with its entrance, if it has one: "Entrance 2, apt 45".
func (s *DoorService) premiseTitle(ctx context.Context, loc string, id int64) (string, error) {
	p, err := s.R.Premises.Get(ctx, id)
	if err != nil {
		return "", err
	}
	label := PremiseLabel(s.I18n, loc, p.Type, p.Number)
	if p.EntranceID != nil {
		label = EntranceLabel(s.I18n, loc, p.EntranceNumber, p.EntranceName) + ", " + label
	}
	return s.inHouse(ctx, loc, p.HouseID, label, false)
}

// trailingNumber splits "Section 4" into the word and the number a sign shows large.
var trailingNumber = regexp.MustCompile(`^(.*?)[\s№#]*(\d[\p{L}\d/-]{0,5})$`)

func splitTrailingNumber(name string) (word, number string) {
	if m := trailingNumber.FindStringSubmatch(name); m != nil {
		return strings.TrimSpace(m[1]), m[2]
	}
	return name, ""
}

// SignPlaceOf is what a sign of a point may say.
func (s *DoorService) SignPlaceOf(ctx context.Context, loc string, p QRPoint) (SignPlace, error) {
	out := SignPlace{Kind: SignEntrance}
	var err error
	if out.HouseID, err = s.pointHouse(ctx, p); err != nil {
		return out, err
	}
	if out.HouseID != 0 {
		if out.House, err = houseName(ctx, s.R, s.I18n, loc, out.HouseID); err != nil {
			return out, err
		}
	}
	switch p.Kind {
	case PointEntrance:
		e, err := s.R.Entrances.Get(ctx, *p.EntranceID)
		if err != nil {
			return out, err
		}
		out.Word, out.Number = splitTrailingNumber(e.Name)
		if e.Name == "" || out.Word == "" {
			out.Word = s.t(loc, "sign.entrance", nil)
		}
		if out.Number == "" {
			out.Number = strconv.Itoa(e.Number)
		}
	case PointHouse:
		out.Word, out.Number = splitTrailingNumber(out.House)
		if out.Word == "" {
			out.Word = s.t(loc, "sign.house", nil)
		}
	case PointPremise:
		x, err := s.R.Premises.Get(ctx, *p.PremiseID)
		if err != nil {
			return out, err
		}
		out.Kind, out.Word, out.Number = SignFlat, s.t(loc, "sign."+string(x.Type), nil), x.Number
	default:
		out.Word, out.Number = splitTrailingNumber(p.Name)
	}
	return out, nil
}

// FreePlace is an entrance or a house that has no code yet.
type FreePlace struct {
	EntranceID int64
	HouseID    int64
	Title      string
}

// FreePlaces returns where a point may still be made, houses and their entrances in the housing stock's order.
func (s *DoorService) FreePlaces(ctx context.Context, loc string) ([]FreePlace, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return nil, err
	}
	ps, err := s.R.QRPoints.Shared(ctx)
	if err != nil {
		return nil, err
	}
	houses, entrances := map[int64]bool{}, map[int64]bool{}
	for _, p := range ps {
		if p.HouseID != nil {
			houses[*p.HouseID] = true
		}
		if p.EntranceID != nil {
			entrances[*p.EntranceID] = true
		}
	}
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return nil, err
	}
	out := []FreePlace{}
	for _, h := range hs {
		if !houses[h.ID] {
			out = append(out, FreePlace{HouseID: h.ID, Title: h.Name})
		}
		es, err := s.R.Entrances.ByHouse(ctx, h.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			if !entrances[e.ID] {
				out = append(out, FreePlace{EntranceID: e.ID, Title: h.Name + ", " + EntranceLabel(s.I18n, loc, e.Number, e.Name)})
			}
		}
	}
	return out, nil
}

// QRModules is a code's picture row by row, "1" for a dark module, without the four empty modules around it that
// scanners need. A quarter of it may be scratched or dirty (level Q).
func QRModules(link string) ([]string, error) {
	c, err := qr.Encode(link, qr.Q)
	if err != nil {
		return nil, err
	}
	rows := make([]string, c.Size)
	for y := range rows {
		row := make([]byte, c.Size)
		for x := range row {
			if row[x] = '0'; c.Black(x, y) {
				row[x] = '1'
			}
		}
		rows[y] = string(row)
	}
	return rows, nil
}

// QRSVG is a bare code as an SVG picture of 80 × 80 mm, the empty edge included.
func QRSVG(link string) (string, error) {
	rows, err := QRModules(link)
	if err != nil {
		return "", err
	}
	side := strconv.Itoa(len(rows) + 8)
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="80mm" height="80mm" viewBox="0 0 ` + side + ` ` + side + `"><rect width="` + side + `" height="` + side + `" fill="#ffffff"/><path fill="#000000" shape-rendering="crispEdges" d="`)
	for y, row := range rows {
		for x := 0; x < len(row); {
			n := x
			for n < len(row) && row[n] == '1' {
				n++
			}
			if n > x {
				b.WriteString("M" + strconv.Itoa(x+4) + " " + strconv.Itoa(y+4) + "h" + strconv.Itoa(n-x) + "v1h-" + strconv.Itoa(n-x) + "z")
			}
			x = n + 1
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
