package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// ActModulePersonMessage is the audit action of msg.dm: a module wrote privately to one holder of its permissions.
const ActModulePersonMessage = "module.person_message"

// msgDM is msg.dm(user, text, {buttons?, silent?, files?}): a private message to one person who holds one of the module's
// own permissions through a role (people.with_permission, people.get or a person setting name them). Anyone else is
// refused: a module never writes to a resident it picked by id, because nobody gave it a purpose for that. Needs
// messages.private and people.read. Returns {queued, shadow, ref}.
func (run *moduleRun) msgDM(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.privateAllowed(); err != nil {
		return nil, err
	}
	if err := run.peopleAllowed(); err != nil {
		return nil, err
	}
	var id int64
	if err := arg(args, 0, &id); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, modrt.Refuse("invalid", "msg.dm takes a person id")
	}
	text, opts, kb, err := run.privateText(args, 1)
	if err != nil {
		return nil, err
	}
	files, err := run.messageFiles(ctx, opts.Files)
	if err != nil {
		return nil, err
	}
	u, err := run.rt.R.Users.Get(ctx, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	holder := false
	if err == nil && u.Status == StatusActive {
		if holder, err = run.rt.holdsOwnPermission(ctx, run.mod, u.ID); err != nil {
			return nil, err
		}
	}
	if !holder {
		return nil, modrt.Refuse("not_a_holder", "person %d does not hold any of the module's permissions through a role", id)
	}
	if run.private >= moduleMsgPremisePerRun {
		return nil, modrt.Refuse("limit", "at most %d private messages per event", moduleMsgPremisePerRun)
	}
	run.private++
	if run.test != nil {
		run.test.refs++
		return ok(map[string]any{"queued": true, "shadow": run.mod.Shadow, "test": true, "ref": fmt.Sprintf("test.%d", run.test.refs)})
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	if !run.rt.privateRate.take(run.mod.Code, run.rt.Now()) {
		return nil, modrt.Refuse("limit", "at most %d private messages an hour", moduleMsgPremisePerHour)
	}
	if err := run.rt.R.Audit.Add(ctx, AuditEntry{At: run.rt.Now(), ActorService: run.mod.Code, Action: ActModulePersonMessage,
		Target:  "user:" + strconv.FormatInt(id, 10),
		Details: map[string]any{"module": run.mod.Code, "shadow": run.mod.Shadow}}); err != nil {
		return nil, err
	}
	m := OutMessage{Text: text, Keyboard: kb, Silent: opts.Silent}
	if run.mod.Shadow {
		m.Text += filesNote(files)
		ids, err := run.shadowPrivate(ctx, "bot.modules.shadowPerson", moduleNameOf(u), m)
		if err != nil {
			return nil, err
		}
		return ok(map[string]any{"queued": false, "shadow": true, "ref": msgRef(ids)})
	}
	ids, err := run.sendWithFiles(ctx, u.ID, m, files)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		run.log("info", "this person does not get messages from the bot: nothing sent", map[string]any{"user": id})
		return ok(map[string]any{"queued": false, "shadow": false, "ref": ""})
	}
	return ok(map[string]any{"queued": true, "shadow": false, "ref": msgRef(ids)})
}

// holdsOwnPermission is whether a person is among the people.with_permission holders of one of the module's own
// permissions: through a role that is neither the automatic Residents role nor Administrator.
func (r *ModuleRuntime) holdsOwnPermission(ctx context.Context, m InstalledModule, userID int64) (bool, error) {
	for _, p := range m.Manifest.Permissions {
		hs, err := r.holders(ctx, m.Code, p.Key)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(hs, func(h PersonRef) bool { return h.ID == userID }) {
			return true, nil
		}
	}
	return false, nil
}
