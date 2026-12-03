package domain

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The bot as a full channel (§9.1, step 5): a person runs step-by-step dialogs about a project in private chat. The
// dialog's state is kept per person (one at a time); each step checks the person's permission and the project's
// parts again, and the last one makes the same domain call as the cabinet.

// ProjectDialogTime is how long a dialog waits for its next answer.
const ProjectDialogTime = 15 * time.Minute

// Dialog kinds; their one-letter codes are in the buttons that start them.
const (
	DialogContribute = "contribute" // a resident's "I contributed"
	DialogRecord     = "record"     // the Money tick records a contribution
	DialogExpense    = "expense"    // the Money or Project tick adds an expense
	DialogClose      = "close"      // the Work or Project tick closes a stage
	DialogPost       = "post"       // the Project tick posts the status to the chats
	DialogCollection = "collection" // the Project tick opens or closes the collection
)

var dialogCodes = map[string]string{"c": DialogContribute, "r": DialogRecord, "e": DialogExpense, "s": DialogClose,
	"p": DialogPost, "g": DialogCollection}

// ProjectDialog is a person's dialog with the bot. Data holds the answers so far (JSON); MessageID and MessageText
// are the dialog's current message, whose buttons go away when the next step comes as a new message; Seq is in
// every button of the current step, so a press on an older one does nothing.
type ProjectDialog struct {
	Messenger, ExternalID string
	UserID, ProjectID     int64
	Kind, Step            string
	Data                  string
	ChatID                string
	MessageID             string
	MessageText           string
	Seq                   int64
	Until                 time.Time
}

// ProjectDialogRepo keeps the bot's dialogs (on ProjectRepo).
type ProjectDialogRepo interface {
	// Dialog returns the person's dialog, expired or not; ErrNotFound when none.
	Dialog(ctx context.Context, messenger, externalID string) (ProjectDialog, error)
	// SaveDialog makes d the person's one dialog.
	SaveDialog(ctx context.Context, d ProjectDialog) error
	DropDialog(ctx context.Context, messenger, externalID string) error
}

// dialogFile is a file sent in a dialog: kept by the messenger's id, fetched again when the dialog saves.
type dialogFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// dialogData are a dialog's answers so far.
type dialogData struct {
	PremiseID *int64       `json:"premise,omitempty"`
	OtherName string       `json:"other,omitempty"`
	Hits      []int64      `json:"hits,omitempty"` // premises the last typed number found (record)
	Amount    int64        `json:"amount,omitempty"`
	Way       PayWayKind   `json:"way,omitempty"`
	Note      *string      `json:"note,omitempty"`
	Day       string       `json:"day,omitempty"`
	What      string       `json:"what,omitempty"`
	StageID   int64        `json:"stage,omitempty"`
	Files     []dialogFile `json:"files,omitempty"`
	// Open: the collection dialog opens (true) or closes (false) the stage's collection.
	Open bool `json:"open,omitempty"`
	// Pin: post the status pinned.
	Pin bool `json:"pin,omitempty"`
}

// Buttons of the bot's project screens: "prj:" then
//
//	l                      the list of projects
//	o:<pid>                the project's card
//	q:<pid>                the oldest contribution of the project waiting for confirmation (To confirm)
//	k:<pid>                a one-time login link to the project's cabinet page
//	w:<pid>:<cid>          ask before withdrawing one's own pending contribution; W:<pid>:<cid> withdraws it
//	d:<code>:<pid>         start a dialog (codes in dialogCodes)
//	a:<pid>:<seq>:<value>  an answer to the dialog's current step
//	x:<pid>:<seq>          cancel the dialog
const projectButtonPrefix = "prj:"

func projButton(parts ...any) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			out = append(out, v)
		case int64:
			out = append(out, strconv.FormatInt(v, 10))
		case int:
			out = append(out, strconv.Itoa(v))
		}
	}
	return projectButtonPrefix + strings.Join(out, ":")
}

// projPress is a parsed "prj:" button.
type projPress struct {
	Op        string
	ProjectID int64
	Arg       int64  // the contribution of w / W, the seq of a / x
	Code      string // the dialog of d
	Value     string // the answer of a
}

func parseProjButton(data string) (projPress, bool) {
	rest, ok := strings.CutPrefix(data, projectButtonPrefix)
	if !ok {
		return projPress{}, false
	}
	f := strings.SplitN(rest, ":", 4)
	num := func(i int) (int64, bool) {
		if i >= len(f) {
			return 0, false
		}
		n, err := strconv.ParseInt(f[i], 10, 64)
		return n, err == nil && n > 0
	}
	b := projPress{Op: f[0]}
	var ok1, ok2 bool
	switch b.Op {
	case "l":
		return b, len(f) == 1
	case "o", "k", "q":
		b.ProjectID, ok1 = num(1)
		return b, ok1 && len(f) == 2
	case "w", "W":
		b.ProjectID, ok1 = num(1)
		b.Arg, ok2 = num(2)
		return b, ok1 && ok2 && len(f) == 3
	case "d":
		if len(f) != 3 || dialogCodes[f[1]] == "" {
			return b, false
		}
		b.Code = f[1]
		b.ProjectID, ok1 = num(2)
		return b, ok1
	case "a":
		b.ProjectID, ok1 = num(1)
		b.Arg, ok2 = num(2)
		if !ok1 || !ok2 || len(f) != 4 {
			return b, false
		}
		b.Value = f[3]
		return b, true
	case "x":
		b.ProjectID, ok1 = num(1)
		b.Arg, ok2 = num(2)
		return b, ok1 && ok2 && len(f) == 3
	}
	return b, false
}

// parseAmount reads an amount someone typed into minor units: "500", "250.50", "250,50", "1 500", "1,500.25",
// with or without the currency. A separator followed by exactly one or two digits at the end is the decimal point;
// the others group thousands. False for anything else, zero, or more than max.
func parseAmount(s string, max int64) (int64, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, cur := range []string{"₴", "грн.", "грн", "uah", "$", "€", "zł", "£"} {
		s = strings.ReplaceAll(s, cur, "")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsSpace(r), r == ' ', r == ' ', r == '\'':
		case r >= '0' && r <= '9', r == '.', r == ',':
			b.WriteRune(r)
		default:
			return 0, false
		}
	}
	s = b.String()
	if s == "" {
		return 0, false
	}
	whole, frac := s, ""
	if i := strings.LastIndexAny(s, ".,"); i >= 0 && len(s)-i-1 >= 1 && len(s)-i-1 <= 2 {
		whole, frac = s[:i], s[i+1:]
	}
	// What is left of the separators groups thousands: 1–3 digits, then groups of exactly three.
	groups := strings.FieldsFunc(whole, func(r rune) bool { return r == '.' || r == ',' })
	if len(groups) == 0 || strings.Count(whole, ".")+strings.Count(whole, ",") != len(groups)-1 {
		return 0, false
	}
	for i, g := range groups {
		if (i > 0 && len(g) != 3) || (i == 0 && len(groups) > 1 && len(g) > 3) {
			return 0, false
		}
	}
	whole = strings.Join(groups, "")
	if len(whole) > 13 {
		return 0, false
	}
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	cents := int64(0)
	if frac != "" {
		if len(frac) == 1 {
			frac += "0"
		}
		c, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, false
		}
		cents = c
	}
	v := units*100 + cents
	return v, v > 0 && v <= max
}

// parseTypedDay reads a day someone typed: "3.12", "03.12.2026", "3/12/26" (day first), "2026-12-03"; a day
// without a year is in today's year. False for anything else.
func parseTypedDay(s string, today time.Time) (string, bool) {
	s = strings.TrimSpace(s)
	if t, err := ParseDay(s); err == nil {
		return Day(t), true
	}
	f := strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '/' || r == '-' || r == ' ' })
	if len(f) < 2 || len(f) > 3 {
		return "", false
	}
	n := make([]int, len(f))
	for i, x := range f {
		v, err := strconv.Atoi(x)
		if err != nil {
			return "", false
		}
		n[i] = v
	}
	year := today.Year()
	if len(n) == 3 {
		year = n[2]
		if year < 100 {
			year += 2000
		}
	}
	t := time.Date(year, time.Month(n[1]), n[0], 0, 0, 0, 0, time.UTC)
	if t.Day() != n[0] || int(t.Month()) != n[1] || year < 2000 || year > 2100 {
		return "", false
	}
	return Day(t), true
}
