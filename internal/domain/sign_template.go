package domain

import (
	"context"
	"embed"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Sign templates: SVG pictures with placeholders that the browser fills and prints with a point's code. The shipped
// designs and a community's own ones are the same thing. The format is described for agents and people in
// internal/mcpserver/sign_guide.md.

// Kinds of templates.
const (
	SignEntrance = "entrance" // hangs where many flats are behind: the visitor types a number
	SignFlat     = "flat"     // on a flat's own door
)

// SignKinds lists the kinds.
var SignKinds = []string{SignEntrance, SignFlat}

const (
	maxSignSVG       = 512 << 10
	maxSignName      = 60
	maxSignTemplates = 100
	minSignQR        = 25.0 // mm, the quiet zone included
)

// SignTemplate is one design.
type SignTemplate struct {
	ID        int64  // 0: shipped with Homelander
	Builtin   string // the shipped design's key ("" for a community's own)
	Name      string
	Kind      string
	HouseID   int64 // 0: every house
	SVG       string
	Enabled   bool
	UpdatedAt time.Time
}

// Key names a template in links and files.
func (t SignTemplate) Key() string {
	if t.Builtin != "" {
		return t.Builtin
	}
	return "own-" + strconv.FormatInt(t.ID, 10)
}

// SignTemplateRepo stores a community's own templates.
type SignTemplateRepo interface {
	List(ctx context.Context) ([]SignTemplate, error)
	Get(ctx context.Context, id int64) (SignTemplate, error)
	Save(ctx context.Context, t *SignTemplate) error
	Delete(ctx context.Context, id int64) error
}

// SignTemplateTarget is the audit target of a template.
func SignTemplateTarget(id int64) string { return "sign_template:" + strconv.FormatInt(id, 10) }

//go:embed signs/*.svg
var signFiles embed.FS

// builtinStyles are the shipped designs, in the order people see them; each has a file per kind.
var builtinStyles = []string{"enamel", "embroidery", "graphic", "artdeco"}

// BuiltinSigns are the shipped designs, named in loc.
func (s *DoorService) BuiltinSigns(loc string) ([]SignTemplate, error) {
	out := make([]SignTemplate, 0, len(builtinStyles)*len(SignKinds))
	for _, kind := range SignKinds {
		for _, style := range builtinStyles {
			b, err := signFiles.ReadFile("signs/" + style + "-" + kind + ".svg")
			if err != nil {
				return nil, err
			}
			out = append(out, SignTemplate{Builtin: style, Name: s.t(loc, "sign.style."+style, nil), Kind: kind, SVG: string(b), Enabled: true})
		}
	}
	return out, nil
}

// SignTemplates returns every template, a community's own first.
func (s *DoorService) SignTemplates(ctx context.Context, loc string) ([]SignTemplate, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return nil, err
	}
	own, err := s.R.SignTemplates.List(ctx)
	if err != nil {
		return nil, err
	}
	builtin, err := s.BuiltinSigns(loc)
	return append(own, builtin...), err
}

// SaveSignTemplate creates a community's template (ID 0) or changes one.
func (s *DoorService) SaveSignTemplate(ctx context.Context, t SignTemplate, a Actor) (SignTemplate, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return SignTemplate{}, err
	}
	t.Name, t.SVG, t.UpdatedAt = strings.Join(strings.Fields(t.Name), " "), strings.TrimSpace(t.SVG), s.Now()
	v := validation{}
	if t.Name == "" {
		v.add("name", "required")
	} else if utf8.RuneCountInString(t.Name) > maxSignName {
		v.add("name", "too_long")
	}
	if !slices.Contains(SignKinds, t.Kind) {
		v.add("kind", "invalid")
	}
	if t.HouseID != 0 {
		if _, err := s.R.Houses.Get(ctx, t.HouseID); errors.Is(err, ErrNotFound) {
			v.add("houseId", "invalid")
		} else if err != nil {
			return SignTemplate{}, err
		}
	}
	if err := v.err(); err != nil {
		return SignTemplate{}, err
	}
	if err := CheckSign(t.Kind, t.SVG); err != nil {
		return SignTemplate{}, &ValidationError{Fields: map[string]string{"svg": "invalid"}, Details: map[string]string{"why": err.Error()}}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if t.ID == 0 {
			all, err := s.R.SignTemplates.List(ctx)
			if err != nil {
				return err
			}
			if len(all) >= maxSignTemplates {
				return &ValidationError{Fields: map[string]string{"name": "too_many"}}
			}
		}
		if err := s.R.SignTemplates.Save(ctx, &t); err != nil {
			return err
		}
		return s.audit(ctx, a, ActSignSaved, SignTemplateTarget(t.ID), map[string]any{"name": t.Name, "kind": t.Kind})
	})
	return t, err
}

// RemoveSignTemplate deletes a community's template; signs already printed keep working.
func (s *DoorService) RemoveSignTemplate(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		t, err := s.R.SignTemplates.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.R.SignTemplates.Delete(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActSignRemoved, SignTemplateTarget(id), map[string]any{"name": t.Name, "kind": t.Kind})
	})
}

// Sign is everything the browser needs to draw a point's sign: the code's link, the words and the designs.
type Sign struct {
	Link      string
	Modules   []string // the code's picture, see QRModules
	Title     string
	Values    map[string]string
	Templates []SignTemplate
}

// SignSample fills a template with made-up words and a code that leads nowhere, to look at a design.
func (s *DoorService) SignSample(loc, kind string) (Sign, error) {
	p := SignPlace{Kind: kind, Word: s.t(loc, "sign.entrance", nil), Number: "4", House: s.t(loc, "sign.house", nil) + " 1"}
	if kind == SignFlat {
		p.Word, p.Number = s.t(loc, "sign.apartment", nil), "128"
	}
	link := strings.TrimRight(s.PublicURL, "/") + VehicleQRPath + strings.Repeat("0", 22)
	m, err := QRModules(link)
	return Sign{Link: link, Modules: m, Values: s.SignValues(loc, p)}, err
}

// SignOf is the sign of a shared point.
func (s *DoorService) SignOf(ctx context.Context, pointID int64, loc string) (Sign, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return Sign{}, err
	}
	p, err := s.R.QRPoints.Get(ctx, pointID)
	if err != nil {
		return Sign{}, err
	}
	if p.Kind == PointPremise {
		return Sign{}, ErrNotFound
	}
	return s.sign(ctx, p, loc)
}

// FlatSign is the sign of a resident's own flat; ErrNotFound while it has no code.
func (s *DoorService) FlatSign(ctx context.Context, userID, premiseID int64, loc string) (Sign, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return Sign{}, err
	}
	if _, err := s.livesIn(ctx, userID, premiseID); err != nil {
		return Sign{}, err
	}
	p, err := s.R.QRPoints.ByPremise(ctx, premiseID)
	if err != nil {
		return Sign{}, err
	}
	return s.sign(ctx, p, loc)
}

func (s *DoorService) sign(ctx context.Context, p QRPoint, loc string) (Sign, error) {
	place, err := s.SignPlaceOf(ctx, loc, p)
	if err != nil {
		return Sign{}, err
	}
	all, err := s.SignTemplates(ctx, loc)
	if err != nil {
		return Sign{}, err
	}
	out := Sign{Link: s.QRLink(p), Values: s.SignValues(loc, place), Templates: slices.DeleteFunc(all, func(t SignTemplate) bool {
		return !t.Enabled || t.Kind != place.Kind || t.HouseID != 0 && t.HouseID != place.HouseID
	})}
	if !p.Rings {
		if err := s.actionWords(ctx, loc, p, out.Values); err != nil {
			return Sign{}, err
		}
	}
	if out.Modules, err = QRModules(out.Link); err != nil {
		return Sign{}, err
	}
	out.Title, err = s.pointTitle(ctx, loc, p, false)
	return out, err
}

// SignValues are the words that fill a template's placeholders for a place.
func (s *DoorService) SignValues(loc string, p SignPlace) map[string]string {
	v := map[string]string{"word": upperFirst(p.Word), "number": p.Number, "house": p.House, "call": s.t(loc, "sign.call."+p.Kind, nil)}
	for i := 1; i <= 3; i++ {
		n := strconv.Itoa(i)
		v["step"+n] = s.t(loc, "sign.step"+n, nil)
	}
	return v
}

// actionWords puts what the code does in place of the ring: the name of the action that opens, or of the first one.
func (s *DoorService) actionWords(ctx context.Context, loc string, p QRPoint, v map[string]string) error {
	offered, err := s.OfferedActions(ctx)
	if err != nil {
		return err
	}
	v["call"], v["step3"] = s.t(loc, "sign.call.action", nil), s.t(loc, "sign.step3Action", nil)
	v["opens"] = "1" // not a word: a template's data-if="opens" draws a key rather than a bell
	views := atPoint(p, offered, true)
	if len(views) == 0 {
		views = atPoint(p, offered, false)
	}
	if len(views) > 0 {
		v["call"] = moduleName(views[0].Label, loc, views[0].Name)
	}
	return nil
}

// SignPlaceholders are the words a template may use as {{word}}.
var SignPlaceholders = []string{"word", "number", "house", "call", "step1", "step2", "step3"}

var signElements = map[string]bool{"svg": true, "g": true, "defs": true, "symbol": true, "use": true, "title": true, "desc": true,
	"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true, "text": true, "tspan": true,
	"linearGradient": true, "radialGradient": true, "stop": true, "clipPath": true, "mask": true, "pattern": true, "image": true}

var (
	signPlaceholder = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	signImage       = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$`)
	signURL         = regexp.MustCompile(`(?i)url\(\s*['"]?([^'")]*)`)
	signHex         = regexp.MustCompile(`^#([0-9a-fA-F]{6})$`)
)

type signError string

func (e signError) Error() string { return string(e) }

// CheckSign says what is wrong with a template: anything active or from outside, an unknown placeholder, a wrong size,
// or a code that would not scan. The message is for whoever draws it.
func CheckSign(kind, svg string) error {
	if len(svg) > maxSignSVG {
		return signError("the file is over 512 KB")
	}
	dec := xml.NewDecoder(strings.NewReader(svg))
	depth, codes := 0, 0
	seen := map[string]bool{}
	text := func(s string) error {
		for _, m := range signPlaceholder.FindAllStringSubmatch(s, -1) {
			if !slices.Contains(SignPlaceholders, m[1]) {
				return signError("unknown placeholder {{" + m[1] + "}}; there are: " + strings.Join(SignPlaceholders, ", "))
			}
			seen[m[1]] = true
		}
		return nil
	}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return signError("not well-formed XML: " + err.Error())
		}
		switch t := tok.(type) {
		case xml.Directive:
			return signError("no DOCTYPE or other declarations")
		case xml.ProcInst:
			if t.Target != "xml" {
				return signError("no processing instructions")
			}
		case xml.CharData:
			if err := text(string(t)); err != nil {
				return err
			}
		case xml.EndElement:
			depth--
		case xml.StartElement:
			name := t.Name.Local
			if t.Name.Space != "http://www.w3.org/2000/svg" {
				return signError("<" + name + "> is outside the SVG namespace; the root needs xmlns=\"http://www.w3.org/2000/svg\"")
			}
			if !signElements[name] {
				return signError("<" + name + "> is not allowed; styles go in attributes, and there are no scripts, filters or foreign objects")
			}
			if (depth == 0) != (name == "svg") {
				return signError("exactly one <svg>, at the root")
			}
			depth++
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
				if err := checkSignAttr(name, a); err != nil {
					return err
				}
				if err := text(a.Value); err != nil {
					return err
				}
			}
			if name == "svg" {
				if err := checkSignSize(attrs["viewBox"]); err != nil {
					return err
				}
			}
			if _, ok := attrs["data-qr"]; ok {
				if codes++; name != "rect" {
					return signError("data-qr goes on a <rect>")
				}
				if err := checkSignCode(attrs); err != nil {
					return err
				}
			}
		}
	}
	if codes != 1 {
		return signError("exactly one <rect data-qr=\"\"> shows where the code goes")
	}
	if kind == SignFlat && !seen["number"] {
		return signError("a flat's sign needs {{number}}")
	}
	return nil
}

func checkSignAttr(element string, a xml.Attr) error {
	name, value := strings.ToLower(a.Name.Local), strings.TrimSpace(a.Value)
	switch {
	case strings.HasPrefix(name, "on"):
		return signError("no event attributes (" + name + ")")
	case name == "href" && element == "image":
		if !signImage.MatchString(value) {
			return signError("an <image> carries its picture inside: data:image/png, jpeg or webp in base64")
		}
	case name == "href" && !strings.HasPrefix(value, "#"):
		return signError("links go only to parts of the picture (#id)")
	}
	for _, m := range signURL.FindAllStringSubmatch(value, -1) {
		if !strings.HasPrefix(m[1], "#") {
			return signError("url() goes only to parts of the picture (#id)")
		}
	}
	return nil
}

func checkSignSize(viewBox string) error {
	f := strings.Fields(strings.ReplaceAll(viewBox, ",", " "))
	if len(f) == 4 && f[0] == "0" && f[1] == "0" {
		w, err1 := strconv.ParseFloat(f[2], 64)
		h, err2 := strconv.ParseFloat(f[3], 64)
		if err1 == nil && err2 == nil && w >= 40 && w <= 1000 && h >= 40 && h <= 1000 {
			return nil
		}
	}
	return signError("viewBox must be \"0 0 W H\" in millimetres, 40 to 1000 each")
}

func checkSignCode(attrs map[string]string) error {
	w, err1 := strconv.ParseFloat(attrs["width"], 64)
	h, err2 := strconv.ParseFloat(attrs["height"], 64)
	if err1 != nil || err2 != nil || w != h || w < minSignQR {
		return signError("the data-qr rect must be a square of at least 25 mm (numbers without units)")
	}
	m := signHex.FindStringSubmatch(attrs["fill"])
	if m == nil {
		return signError("the data-qr rect needs fill=\"#rrggbb\", the colour of the code's modules")
	}
	n, _ := strconv.ParseUint(m[1], 16, 32)
	if lum := 0.299*float64(n>>16) + 0.587*float64(n>>8&255) + 0.114*float64(n&255); lum > 110 {
		return signError("the code's colour is too light to scan: use a dark one on a light background")
	}
	return nil
}
