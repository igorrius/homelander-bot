package domain

import (
	"errors"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The texts of a poll in Telegram: the chat announcement, the private
// ballot in its steps, and the results. All are Telegram HTML; everything an
// admin or a resident wrote is escaped.

type ballotStep int

const (
	stepChoose    ballotStep = iota // the answers to press
	stepAccepted                    // the unit's vote, with Change vote
	stepConfirm                     // someone of the flat already voted: change it?
	stepClosed                      // the poll ended
	stepCancelled                   // the poll was cancelled
	stepStale                       // an old ballot message
)

const (
	barCells     = 15
	maxTableText = 20 // option text in the results table, in runes
)

// pollTime shows a time in the community's time zone.
func pollTime(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	return t.In(loc).Format("02.01.2006 15:04 MST")
}

func esc(s string) string { return html.EscapeString(s) }

func optionText(tr Translator, loc string, p Poll, i int) string {
	if i < 0 || i >= len(p.Options) {
		return ""
	}
	if p.Standard {
		return tr.T(loc, "polls.option."+p.Options[i].Text, nil, nil)
	}
	return p.Options[i].Text
}

// answerText is the options of a mask, as people read them.
func answerText(tr Translator, loc string, p Poll, mask uint16) string {
	var out []string
	for _, i := range maskOptions(mask) {
		out = append(out, optionText(tr, loc, p, i))
	}
	return strings.Join(out, ", ")
}

// rulesLine says who votes, how votes count and until when.
func rulesLine(tr Translator, loc string, p Poll, statuses []string, tz *time.Location) string {
	parts := []string{}
	if len(statuses) > 0 {
		parts = append(parts, tr.T(loc, "polls.who", map[string]any{"Statuses": esc(strings.Join(statuses, ", "))}, nil))
	}
	parts = append(parts, tr.T(loc, "polls.count."+string(p.Count), nil, nil),
		tr.T(loc, "polls.until", map[string]any{"Until": pollTime(p.EndsAt, tz)}, nil))
	return strings.Join(parts, " · ")
}

func turnoutLine(tr Translator, loc string, p Poll, voted, eligible int, withPercent bool) string {
	line := tr.T(loc, "polls.turnout."+string(p.Count), map[string]any{"Voted": voted, "Eligible": eligible}, nil)
	if withPercent && eligible > 0 {
		line += " (" + strconv.Itoa(percent(voted, eligible)) + "%)"
	}
	return line
}

// resultsTable is the options with bars, counts and percents in a <pre>
// block, plus the full texts of options it had to cut.
func resultsTable(tr Translator, loc string, p Poll, r PollResult) string {
	names := make([]string, len(p.Options))
	var full []string
	width, countWidth := 0, 1
	for i := range p.Options {
		name := optionText(tr, loc, p, i)
		if utf8.RuneCountInString(name) > maxTableText {
			full = append(full, strconv.Itoa(i+1)+". "+esc(name))
			name = string([]rune(name)[:maxTableText-1]) + "…"
		}
		names[i] = name
		width = max(width, utf8.RuneCountInString(name))
	}
	for _, n := range r.Counts {
		countWidth = max(countWidth, len(strconv.Itoa(n)))
	}
	var rows []string
	for i, name := range names {
		n := 0
		if i < len(r.Counts) {
			n = r.Counts[i]
		}
		filled := 0
		if r.Cast > 0 {
			filled = (n*barCells*2 + r.Cast) / (r.Cast * 2)
		}
		row := esc(name) + strings.Repeat(" ", width-utf8.RuneCountInString(name)+2) +
			strings.Repeat("█", filled) + strings.Repeat("░", barCells-filled) + "  " +
			pad(strconv.Itoa(n), countWidth) + " · " + pad(strconv.Itoa(percent(n, r.Cast)), 3) + "%"
		rows = append(rows, row)
	}
	out := "<pre>" + strings.Join(rows, "\n") + "</pre>"
	if len(full) > 0 {
		out = strings.Join(full, "\n") + "\n" + out
	}
	return out
}

func pad(s string, n int) string { return strings.Repeat(" ", max(0, n-len(s))) + s }

func pollHeader(p Poll) string {
	h := "📊 <b>" + esc(p.Question) + "</b>"
	if p.Description != "" {
		h += "\n" + esc(p.Description)
	}
	return h
}

// renderAnnouncement is the chat message of a poll: pinned while it runs and
// edited with the turnout (and results, when res is given).
func renderAnnouncement(tr Translator, loc string, p Poll, statuses []string, voted, eligible int, res *PollResult,
	botURL string, tz *time.Location) OutMessage {
	lines := []string{pollHeader(p), "", rulesLine(tr, loc, p, statuses, tz), turnoutLine(tr, loc, p, voted, eligible, false)}
	if res != nil {
		lines = append(lines, "", resultsTable(tr, loc, p, *res))
	}
	m := OutMessage{HTML: true}
	switch p.State {
	case PollClosed:
		lines = append(lines, "", "<i>"+esc(tr.T(loc, "polls.ended", nil, nil))+"</i>")
	case PollCancelled:
		lines = append(lines, "", tr.T(loc, "polls.cancelled", map[string]any{"Reason": esc(p.CancelReason)}, nil))
	default:
		m.Keyboard = [][]LinkButton{{{Text: tr.T(loc, "polls.vote", nil, nil),
			URL: strings.TrimRight(botURL, "/") + "?start=poll_" + strconv.FormatInt(p.ID, 10)}}}
	}
	m.Text = strings.Join(lines, "\n")
	return m
}

// renderResults is the message posted to the chats when a poll closes.
func renderResults(tr Translator, loc string, p Poll, statuses []string, r PollResult) OutMessage {
	who := tr.T(loc, "polls.count."+string(p.Count), nil, nil)
	if len(statuses) > 0 {
		who = tr.T(loc, "polls.who", map[string]any{"Statuses": esc(strings.Join(statuses, ", "))}, nil) + " · " + who
	}
	lines := []string{tr.T(loc, "polls.results.title", map[string]any{"Question": esc(p.Question)}, nil), who,
		turnoutLine(tr, loc, p, r.Cast, r.Eligible, true), "", resultsTable(tr, loc, p, r)}
	if r.Passed != nil {
		key := "polls.results.failed"
		if *r.Passed {
			key = "polls.results.passed"
		}
		lines = append(lines, "", tr.T(loc, key, nil, nil))
	}
	return OutMessage{Text: strings.Join(lines, "\n"), HTML: true}
}

func unitLine(tr Translator, loc string, ub UnitBallot) string {
	if ub.Unit.UserID != 0 || ub.Number == "" {
		return ""
	}
	return esc(flatText(tr, loc, ub))
}

// flatText names the premise of a unit ballot: "кв. 512 · Будинок 1".
func flatText(tr Translator, loc string, ub UnitBallot) string {
	house := ub.HouseName
	if house == "" {
		house = tr.T(loc, "premise.common", nil, nil)
	}
	return tr.T(loc, "polls.ballot.flat", map[string]any{"Premise": PremiseLabel(tr, loc, ub.Type, ub.Number), "House": house}, nil)
}

// renderBallot is a voter's private message about one unit. mask is what the
// step shows: the ticked tiles, or the answer to confirm. multiUnit adds
// "Other apartment" for a person who votes for several.
func renderBallot(tr Translator, loc string, p Poll, ub UnitBallot, step ballotStep, mask uint16, multiUnit bool, tz *time.Location) OutMessage {
	if step == stepStale {
		return OutMessage{Text: esc(tr.T(loc, "polls.ballot.stale", nil, nil)), HTML: true}
	}
	lines := []string{pollHeader(p)}
	if u := unitLine(tr, loc, ub); u != "" {
		lines = append(lines, u)
	}
	lines = append(lines, tr.T(loc, "polls.until", map[string]any{"Until": pollTime(p.EndsAt, tz)}, nil), "")
	key, version := ub.Unit.Key(), 0
	if ub.Ballot != nil {
		version = ub.Ballot.Version
	}
	m := OutMessage{HTML: true}
	other := []LinkButton{{Text: tr.T(loc, "polls.ballot.otherFlat", nil, nil), Data: pollButton("u", p.ID, "", 0, 0)}}
	switch step {
	case stepChoose:
		if p.Multiple {
			hint := tr.T(loc, "polls.ballot.pickAny", nil, nil)
			if p.MaxChoices > 0 {
				hint = tr.T(loc, "polls.ballot.pickMax", map[string]any{"N": p.MaxChoices}, nil)
			}
			lines = append(lines, hint)
			for i := range p.Options {
				box := "☐ "
				if mask&(1<<i) != 0 {
					box = "☑ "
				}
				m.Keyboard = append(m.Keyboard, []LinkButton{{Text: box + optionText(tr, loc, p, i),
					Data: pollButton("t", p.ID, key, mask^(1<<i), version)}})
			}
			m.Keyboard = append(m.Keyboard, []LinkButton{{Text: tr.T(loc, "polls.ballot.done", nil, nil),
				Data: pollButton("d", p.ID, key, mask, version)}})
		} else {
			lines = append(lines, tr.T(loc, "polls.ballot.choose", nil, nil))
			var row []LinkButton
			for i := range p.Options {
				row = append(row, LinkButton{Text: optionText(tr, loc, p, i), Data: pollButton("v", p.ID, key, 1<<i, version)})
			}
			if len(row) <= 2 {
				m.Keyboard = [][]LinkButton{row}
			} else {
				for _, b := range row {
					m.Keyboard = append(m.Keyboard, []LinkButton{b})
				}
			}
		}
		if multiUnit {
			m.Keyboard = append(m.Keyboard, other)
		}
	case stepAccepted:
		answer := ""
		if ub.Ballot != nil {
			answer = answerText(tr, loc, p, ub.Ballot.Mask)
		}
		if ub.ByOther && ub.Ballot != nil {
			lines = append(lines, tr.T(loc, "polls.ballot.flatVoted", map[string]any{"Answer": esc(answer), "Name": esc(ub.CastByName),
				"At": pollTime(ub.Ballot.CastAt, tz)}, nil))
		} else {
			lines = append(lines, tr.T(loc, "polls.ballot.accepted", map[string]any{"Answer": esc(answer)}, nil))
		}
		m.Keyboard = [][]LinkButton{{{Text: tr.T(loc, "polls.ballot.change", nil, nil), Data: pollButton("e", p.ID, key, 0, version)}}}
		if multiUnit {
			m.Keyboard = append(m.Keyboard, other)
		}
	case stepConfirm:
		cur := ""
		at := ""
		if ub.Ballot != nil {
			cur, at = answerText(tr, loc, p, ub.Ballot.Mask), pollTime(ub.Ballot.CastAt, tz)
		}
		lines = append(lines,
			tr.T(loc, "polls.ballot.alreadyVoted", map[string]any{"Answer": esc(cur), "Name": esc(ub.CastByName), "At": at}, nil),
			tr.T(loc, "polls.ballot.confirm", map[string]any{"Answer": esc(answerText(tr, loc, p, mask))}, nil))
		m.Keyboard = [][]LinkButton{{
			{Text: tr.T(loc, "polls.ballot.yes", nil, nil), Data: pollButton("c", p.ID, key, mask, version)},
			{Text: tr.T(loc, "polls.ballot.no", nil, nil), Data: pollButton("n", p.ID, key, 0, version)},
		}}
	case stepClosed:
		if ub.Ballot != nil {
			lines = append(lines, tr.T(loc, "polls.ballot.accepted", map[string]any{"Answer": esc(answerText(tr, loc, p, ub.Ballot.Mask))}, nil))
		}
		lines = append(lines, "<i>"+esc(tr.T(loc, "polls.ended", nil, nil))+"</i>")
	case stepCancelled:
		lines = append(lines, tr.T(loc, "polls.cancelled", map[string]any{"Reason": esc(p.CancelReason)}, nil))
	}
	m.Text = strings.Join(lines, "\n")
	return m
}

// pollButtonData is a poll button's data: poll:<op>:<poll>:<unit>:<mask>:<version>.
type pollButtonData struct {
	Op      string
	PollID  int64
	Unit    string
	Mask    uint16
	Version int
}

func pollButton(op string, pollID int64, unit string, mask uint16, version int) string {
	return "poll:" + op + ":" + strconv.FormatInt(pollID, 10) + ":" + unit + ":" + strconv.Itoa(int(mask)) + ":" + strconv.Itoa(version)
}

var errBadPollButton = errors.New("bad poll button")

func parsePollButton(data string) (pollButtonData, error) {
	rest, ok := strings.CutPrefix(data, "poll:")
	parts := strings.Split(rest, ":")
	if !ok || len(parts) != 5 || parts[0] == "" {
		return pollButtonData{}, errBadPollButton
	}
	id, err1 := strconv.ParseInt(parts[1], 10, 64)
	mask, err2 := strconv.ParseUint(parts[3], 10, 16)
	ver, err3 := strconv.Atoi(parts[4])
	if err1 != nil || err2 != nil || err3 != nil || id <= 0 || ver < 0 {
		return pollButtonData{}, errBadPollButton
	}
	return pollButtonData{Op: parts[0], PollID: id, Unit: parts[2], Mask: uint16(mask), Version: ver}, nil
}
