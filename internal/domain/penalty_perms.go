package domain

import (
	"strconv"
	"strings"
	"time"
)

// MinPenaltyDuration is the shortest timed penalty; Telegram reads anything
// under 30 seconds as forever.
const MinPenaltyDuration = 5 * time.Minute

// ParseDuration reads "30m", "2h", "1d", "7d" or "forever".
func ParseDuration(s string) (d time.Duration, forever bool, err error) {
	bad := &ValidationError{Fields: map[string]string{"duration": "invalid"}}
	if strings.EqualFold(s, "forever") {
		return 0, true, nil
	}
	if len(s) < 2 {
		return 0, false, bad
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return 0, false, bad
	}
	switch strings.ToLower(s[len(s)-1:]) {
	case "m":
		d = time.Duration(n) * time.Minute
	case "h":
		d = time.Duration(n) * time.Hour
	case "d":
		d = time.Duration(n) * 24 * time.Hour
	default:
		return 0, false, bad
	}
	if d < MinPenaltyDuration {
		return 0, false, bad
	}
	return d, false, nil
}

// restricts reports whether a kind is carried out with Restrict.
func (k PenaltyKind) restricts() bool { return k == PenaltyMute || k == PenaltyNoMedia }

// lasting reports whether a kind stays active until it ends or is lifted.
func (k PenaltyKind) lasting() bool { return k.restricts() || k == PenaltyBan }

// needsSupergroup reports whether Telegram allows a kind only in supergroups.
func (k PenaltyKind) needsSupergroup() bool { return k.lasting() || k == PenaltyKick }

func (k PenaltyKind) valid() bool {
	switch k {
	case PenaltyWarning, PenaltyMute, PenaltyNoMedia, PenaltyKick, PenaltyBan, PenaltyDelete:
		return true
	}
	return false
}

// Effective is what a person may send in a chat given every penalty active
// there: each restriction takes its rights away, the others take nothing.
func Effective(active []Penalty) Permissions {
	p := AllPermissions
	for _, x := range active {
		switch x.Kind {
		case PenaltyMute:
			p = Permissions{}
		case PenaltyNoMedia:
			p.Media, p.Other, p.Previews = false, false, false
		}
	}
	return p
}
