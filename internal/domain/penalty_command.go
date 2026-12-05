package domain

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MaxPurgeHours is how far back /purge reaches: Telegram cannot delete older messages.
const MaxPurgeHours = 48

// Command is a moderation command an admin sends in reply to a message.
type Command struct {
	Name     string // warn, mute, media, del, purge, kick, ban, lift
	Duration *time.Duration
	Forever  bool
	Hours    int    // purge
	Rule     string // the cited item numbers, such as 3.1 or 2.2,4.1; "" = none
	Note     string
}

// Kind is the penalty a command gives; "" for lift.
func (c Command) Kind() PenaltyKind {
	switch c.Name {
	case "warn":
		return PenaltyWarning
	case "mute":
		return PenaltyMute
	case "media":
		return PenaltyNoMedia
	case "del", "purge":
		return PenaltyDelete
	case "kick":
		return PenaltyKick
	case "ban":
		return PenaltyBan
	}
	return ""
}

var durationLike = regexp.MustCompile(`^-?\d+[a-zA-Z]$`)

// ParseCommand reads a moderation command. ok is false for text that is not
// one of ours (another command, one for another bot, plain text); err is set
// for our command with bad arguments.
func ParseCommand(text, botUsername string) (c Command, ok bool, err error) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return Command{}, false, nil
	}
	name, at, addressed := strings.Cut(strings.TrimPrefix(fields[0], "/"), "@")
	if addressed && !strings.EqualFold(at, botUsername) {
		return Command{}, false, nil
	}
	c.Name = strings.ToLower(name)
	args := fields[1:]
	bad := &ValidationError{Fields: map[string]string{"command": "invalid"}}
	switch c.Name {
	case "lift":
		return c, true, nil // lift takes nothing; extra words are ignored
	case "warn", "del", "kick":
	case "mute", "media":
		if len(args) == 0 {
			return c, true, bad
		}
		if err := c.duration(args[0]); err != nil {
			return c, true, err
		}
		args = args[1:]
	case "ban":
		c.Forever = true
		if len(args) > 0 && (strings.EqualFold(args[0], "forever") || durationLike.MatchString(args[0])) {
			if err := c.duration(args[0]); err != nil {
				return c, true, err
			}
			args = args[1:]
		}
	case "purge":
		if len(args) == 0 {
			return c, true, bad
		}
		h, err := strconv.Atoi(args[0])
		if err != nil || h <= 0 || h > MaxPurgeHours {
			return c, true, &ValidationError{Fields: map[string]string{"hours": "out_of_range"}}
		}
		c.Hours, args = h, args[1:]
	default:
		return Command{}, false, nil
	}
	if len(args) > 0 && RuleNumbers.MatchString(args[0]) {
		c.Rule, args = args[0], args[1:]
	}
	c.Note = strings.Join(args, " ")
	return c, true, nil
}

func (c *Command) duration(s string) error {
	d, forever, err := ParseDuration(s)
	if err != nil {
		return err
	}
	c.Forever = forever
	if !forever {
		c.Duration = &d
	}
	return nil
}
