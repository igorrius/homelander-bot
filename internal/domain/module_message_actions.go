package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Message actions: a person hands a module one message. The module declares what it takes (message_actions: a title,
// the permission that guards it, the kinds of content), and there are two ways in: the person forwards the message to
// the bot in private and picks the action, or replies to it with the action's command in a chat an admin chose. Either
// way the core checks the person's permission first, then gives the module that one message (its text, its photos and
// PDFs as files of the module) as a message:<name> event, answered like an action. group.message stays anonymous.

// ModuleEventMessage starts the event of a message action: message:<name>. Like an action's event it is not listed in
// events.
const ModuleEventMessage = "message:"

// How a message came to a module (via in the event, surface in the audit log).
const (
	MessageViaForward = "forward"
	MessageViaCommand = "command"
)

// MessageText is the accept entry of a message's text, beside the file kinds.
const MessageText = "text"

// Guards of message actions.
const (
	moduleMaxMessageActions = 10
	// messageMaxParts is the most messages one forward takes together.
	messageMaxParts = 20
)

// ModuleMessageAction is something a module does with a message a person hands it.
type ModuleMessageAction struct {
	Name        string            `json:"name"`
	Title       map[string]string `json:"title"`
	Description map[string]string `json:"description,omitempty"`
	// Permission is the short key of the module's own permission that guards it.
	Permission string `json:"permission"`
	// Accept is what it takes: text, image, pdf (none: all of them).
	Accept []string `json:"accept,omitempty"`
	// Command runs it in a group, as a reply to the message ("vote" for /vote); "": only by forwarding to the bot.
	Command string `json:"command,omitempty"`
	// Chats is the key of the destinations setting where an admin chooses the chats the command works in.
	Chats string `json:"chats,omitempty"`
}

// key names the action among all of the module's: in the audit log, the limits and the switches (SetActionsOff).
func (a ModuleMessageAction) key() string { return ModuleEventMessage + a.Name }

func (a ModuleMessageAction) accepts(kind string) bool {
	return len(a.Accept) == 0 || slices.Contains(a.Accept, kind)
}

// takes is what of the messages the action takes: their text, and the files that look like a kind it accepts.
func (a ModuleMessageAction) takes(msgs []IncomingMessage) (text string, files, left []IncomingFile) {
	var texts []string
	for _, m := range msgs {
		if t := strings.TrimSpace(m.Text); t != "" && a.accepts(MessageText) {
			texts = append(texts, t)
		}
		for _, f := range m.Files {
			if k := f.kind(); k != "" && a.accepts(k) && len(files) < moduleMsgMaxFiles {
				files = append(files, f)
			} else {
				left = append(left, f)
			}
		}
	}
	return strings.Join(texts, "\n\n"), files, left
}

// kind is the file store's kind of a file by what the messenger says of it, "" for one the store does not keep; the
// bytes are checked once it is read.
func (f IncomingFile) kind() string {
	switch {
	case f.Photo, strings.HasPrefix(f.MIME, "image/"):
		return FileKindImage
	case f.MIME == "application/pdf", strings.HasSuffix(strings.ToLower(f.Name), ".pdf"):
		return FileKindPDF
	}
	return ""
}

// label is how the bot names a file to the person.
func (f IncomingFile) label() string { return cmp.Or(f.Name, "photo.jpg") }

func checkMessageActions(v validation, m *ModuleManifest) {
	if len(m.MessageActions) > moduleMaxMessageActions {
		v.add("message_actions", "too_many")
	}
	seen, commands := map[string]bool{}, map[string]bool{}
	for i, a := range m.MessageActions {
		f := "message_actions." + strconv.Itoa(i)
		if !moduleActionNameRe.MatchString(a.Name) {
			v.add(f+".name", "invalid")
		} else if seen[a.Name] {
			v.add(f+".name", "duplicate")
		}
		seen[a.Name] = true
		checkLocalized(v, f+".title", a.Title, 40, true)
		checkLocalized(v, f+".description", a.Description, 200, false)
		if a.Permission == "" {
			v.add(f+".permission", "required")
		} else if _, ok := m.RolePermission(a.Permission); !ok {
			v.add(f+".permission", "unknown_permission")
		}
		for _, k := range a.Accept {
			if k != MessageText && !slices.Contains(FileKinds, k) {
				v.add(f+".accept", "invalid")
			}
		}
		if a.Command == "" {
			if a.Chats != "" {
				v.add(f+".chats", "needs_command")
			}
			continue
		}
		_, penalty, _ := ParseCommand("/"+a.Command, "")
		switch {
		case !modPageCommandRe.MatchString(a.Command):
			v.add(f+".command", "invalid")
		case penalty || slices.Contains(ReservedBotCommands, a.Command):
			v.add(f+".command", "reserved")
		case commands[a.Command]:
			v.add(f+".command", "duplicate")
		}
		commands[a.Command] = true
		if a.Chats == "" {
			v.add(f+".chats", "required")
		} else if !slices.ContainsFunc(m.Settings.Fields, func(s ModuleSettingField) bool {
			return s.Key == a.Chats && s.Type == SettingDestinations
		}) {
			v.add(f+".chats", "unknown_setting")
		}
	}
}

// MessageAction returns the declared message action named name.
func (m *ModuleManifest) MessageAction(name string) (ModuleMessageAction, bool) {
	i := slices.IndexFunc(m.MessageActions, func(a ModuleMessageAction) bool { return a.Name == name })
	if i < 0 {
		return ModuleMessageAction{}, false
	}
	return m.MessageActions[i], true
}

// mayHand says whether a person may hand the module a message for a.
func mayHand(m InstalledModule, a ModuleMessageAction, u User) bool {
	return a.Permission != "" && u.Can(ModulePermission(m.Code, a.Permission))
}

// IncomingMessage is a message a person hands the bot: its text or caption and its files. One with neither is
// something the bot cannot take (a video, a sticker).
type IncomingMessage struct {
	Text  string
	Files []IncomingFile
	// FromExternalID is who first wrote it, by their messenger account; "" when the messenger does not say.
	FromExternalID string
	At             time.Time // when it was first written
}

// ModuleMessageActionView is a message action a person may use now.
type ModuleMessageActionView struct {
	ModuleMessageAction
	Module     string
	ModuleName map[string]string
}

// MessageActionsFor lists the message actions a person may use now: of running modules, not switched off, guarded by
// a module permission they hold.
func (r *ModuleRuntime) MessageActionsFor(ctx context.Context, userID int64) ([]ModuleMessageActionView, error) {
	u, err := r.presser(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return nil, err
	}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []ModuleMessageActionView
	for _, m := range mods {
		if !m.Running() {
			continue
		}
		for _, a := range m.Manifest.MessageActions {
			if !m.ActionOff(a.key()) && mayHand(m, a, u) {
				out = append(out, ModuleMessageActionView{ModuleMessageAction: a, Module: m.Code, ModuleName: m.Manifest.Name})
			}
		}
	}
	return out, nil
}

// MessageCall is a message handed to a module.
type MessageCall struct {
	Via       string // MessageViaForward or MessageViaCommand
	Messenger string
	Messages  []IncomingMessage
	// Args is what followed the command.
	Args string
	// Place is where the command was given ("chat:<id>[:<topic>]"), "" for a forward or when the bot may not write
	// there; MessageID is the message there it was about.
	Place, MessageID string
	Locale           string
	// Fetch reads a file of the message from the messenger.
	Fetch func(ctx context.Context, fileID string, limit int64) ([]byte, error)
}

// MessageResult is what came of a handed message: the module's answer and the files it did not get, by name. Error may
// also be "empty": there was nothing the action takes, and the module did not run.
type MessageResult struct {
	ModuleActionResult
	Left []string
}

// RunMessageAction hands a message to a module for a person and returns its answer. Like RunAction it checks the
// module, the switch and the person's permission before anything of the message is read, applies the core's limits and
// writes every call to the audit log. The message's files become uploads of the person among the module's files: when
// the module takes the message they stay with it, except those it prefilled into a form it answers with, which wait
// for that form like any upload.
func (r *ModuleRuntime) RunMessageAction(ctx context.Context, code, name string, userID int64, c MessageCall) (MessageResult, error) {
	m, err := r.R.InstalledModules.Get(ctx, code)
	if errors.Is(err, ErrNotFound) {
		return MessageResult{}, ErrActionUnavailable
	}
	if err != nil {
		return MessageResult{}, err
	}
	a, ok := m.Manifest.MessageAction(name)
	if !ok || !m.Running() {
		return MessageResult{}, ErrActionUnavailable
	}
	done := func(result string, err error, res MessageResult) (MessageResult, error) {
		if aerr := r.auditAction(ctx, code, a.key(), userID, c.Via, result); aerr != nil {
			return MessageResult{}, aerr
		}
		return res, err
	}
	u, err := r.presser(ctx, userID)
	if err != nil {
		return MessageResult{}, err
	}
	if !mayHand(m, a, u) {
		return done(ActionResultForbidden, ErrActionForbidden, MessageResult{})
	}
	if m.ActionOff(a.key()) {
		return done(ActionResultOff, ErrActionUnavailable, MessageResult{})
	}
	if r.actionLimited(code, a.key(), userID) {
		return done(ActionResultLimited, nil, MessageResult{ModuleActionResult: ModuleActionResult{Error: "limited"}})
	}
	text, take, skip := a.takes(c.Messages)
	var res MessageResult
	for _, f := range skip {
		res.Left = append(res.Left, f.label())
	}
	files, ids := []map[string]any{}, []int64{}
	for _, f := range take {
		sf, err := r.takeFile(ctx, code, a, userID, f, c.Fetch)
		var ve *ValidationError
		if errors.As(err, &ve) || errors.Is(err, ErrFileTooBig) {
			res.Left = append(res.Left, f.label())
			continue
		}
		if err != nil {
			r.Log.Warn("a message's file was not taken", "module", code, "err", err)
			res.Error = "failed"
			return done(res.Error, nil, res)
		}
		files, ids = append(files, fileInfo(sf)), append(ids, sf.ID)
	}
	if text == "" && len(files) == 0 {
		res.Error = "empty"
		return done(res.Error, nil, res)
	}
	payload, err := r.pagePayload(ctx, m, u, c.Via, c.Locale)
	if err != nil {
		return MessageResult{}, err
	}
	delete(payload, "surface")
	for k, v := range map[string]any{"action": name, "via": c.Via, "text": text, "files": files, "messages": len(c.Messages),
		"args": c.Args, "place": nil, "message": nil, "author": nil, "at": nil} {
		payload[k] = v
	}
	if c.Place != "" {
		payload["place"], payload["message"] = c.Place, c.MessageID
	}
	if len(c.Messages) > 0 && !c.Messages[0].At.IsZero() {
		payload["at"] = c.Messages[0].At.UTC().Format(time.RFC3339)
	}
	if id, err := r.messageAuthor(ctx, m, c); err != nil {
		return MessageResult{}, err
	} else if id > 0 {
		payload["author"] = id
	}
	claim := newFormClaim(ids)
	claim.forms = m.Manifest.Forms
	res.ModuleActionResult, err = r.runAction(context.WithValue(ctx, formClaimKey{}, claim), m, a.key(), payload)
	if err != nil {
		return MessageResult{}, err
	}
	if res.Error == "" && claim.attached > 0 {
		r.Files.Attached()
	}
	result := res.outcome()
	r.actionOutcome(ctx, m, a.key(), result)
	return done(result, nil, res)
}

// takeFile reads one file of a message into the module's files, as an upload of the person nothing took yet.
func (r *ModuleRuntime) takeFile(ctx context.Context, code string, a ModuleMessageAction, userID int64, f IncomingFile,
	fetch func(context.Context, string, int64) ([]byte, error)) (StoredFile, error) {
	if r.Files == nil || fetch == nil {
		return StoredFile{}, errors.New("no way to read or keep files")
	}
	if f.Size > MaxDocumentSize {
		return StoredFile{}, ErrFileTooBig
	}
	data, err := fetch(ctx, f.ID, MaxDocumentSize)
	if err != nil {
		return StoredFile{}, err
	}
	return r.Files.Upload(ctx, ModuleFileOwner(code), userID, UploadFile{Name: f.label(), Data: data}, a.Accept, moduleFilesQuota)
}

// messageAuthor is who first wrote the message, for a module that may read people: their user id, only when all of it
// is one person's and they hold one of the module's own permissions through a role. 0 otherwise: the module never
// learns of anyone else, not even that it could not.
func (r *ModuleRuntime) messageAuthor(ctx context.Context, m InstalledModule, c MessageCall) (int64, error) {
	if !m.Manifest.People.Read || len(c.Messages) == 0 {
		return 0, nil
	}
	ext := c.Messages[0].FromExternalID
	if ext == "" || slices.ContainsFunc(c.Messages, func(x IncomingMessage) bool { return x.FromExternalID != ext }) {
		return 0, nil
	}
	ch, err := r.R.Channels.GetByExternal(ctx, c.Messenger, ext)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	holds, err := r.holdsOwnPermission(ctx, m, ch.UserID)
	if err != nil || !holds {
		return 0, err
	}
	return ch.UserID, nil
}

// messageCommand finds the message action a group command runs in a place: of a running module, not switched off,
// with the place among the chats an admin chose for it.
func (r *ModuleRuntime) messageCommand(ctx context.Context, command string, chat, topic int64) (InstalledModule, ModuleMessageAction, bool, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return InstalledModule{}, ModuleMessageAction{}, false, err
	}
	for _, m := range mods {
		for _, a := range m.Manifest.MessageActions {
			if a.Command == command && m.Running() && !m.ActionOff(a.key()) &&
				inPlaces(m.settingValues()[a.Chats], chat, topic) {
				return m, a, true, nil
			}
		}
	}
	return InstalledModule{}, ModuleMessageAction{}, false, nil
}

// inPlaces says whether a destinations value covers a place: the chat with all its topics, or that very topic.
func inPlaces(value json.RawMessage, chat, topic int64) bool {
	var ds []string
	_ = json.Unmarshal(value, &ds)
	return slices.ContainsFunc(ds, func(d string) bool {
		c, t, ok := parseDestination(d)
		return ok && c == chat && (t == 0 || t == topic)
	})
}

// formatDestination is parseDestination's inverse.
func formatDestination(chat, topic int64) string {
	if topic == 0 {
		return fmt.Sprintf("chat:%d", chat)
	}
	return fmt.Sprintf("chat:%d:%d", chat, topic)
}

// checkMessageCommands refuses a group command another installed module already has.
func (r *ModuleRuntime) checkMessageCommands(ctx context.Context, m ModuleManifest) error {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return err
	}
	for _, o := range mods {
		if o.Code == m.Code {
			continue
		}
		for _, theirs := range o.Manifest.MessageActions {
			for i, a := range m.MessageActions {
				if a.Command != "" && a.Command == theirs.Command {
					return &ValidationError{Fields: map[string]string{"message_actions." + strconv.Itoa(i) + ".command": "taken"},
						Details: map[string]string{"module": o.Code}}
				}
			}
		}
	}
	return nil
}
