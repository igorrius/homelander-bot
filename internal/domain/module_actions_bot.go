package domain

import (
	"context"
	"errors"
	"strings"
)

// The bot's menu of module actions (#237): /services in a private chat lists what the person may use now, a press
// runs it (after "Are you sure?" when the action asks for it) and the answer replaces the menu's text, with the menu
// under it to go on. Nothing in a button is trusted: every press looks the person and their access up again.

// ActionButtonPrefix starts the data of the menu's buttons: "ma:" (the menu again), "ma:<module>:<action>" (run it,
// or ask first) and "ma:<module>:<action>:y" (run it, confirmed). Module codes (≤ 31) and action names (≤ 24) keep
// it within Telegram's 64 bytes.
const ActionButtonPrefix = "ma:"

// ModuleActionsBot answers /services and the presses of its menu.
type ModuleActionsBot struct {
	RT         *ModuleRuntime
	Messengers Messengers
	// PublicURL is the site's address: page forms open as a Mini App under it, and site links get it ("": neither).
	PublicURL string
}

// InMenuFor says whether /services is in the person's menu: while they have an action to use.
func (b *ModuleActionsBot) InMenuFor(ctx context.Context, u User) bool {
	if u.Status != StatusActive || !b.RT.withActions.Load() {
		return false
	}
	views, err := b.RT.BotActionsFor(ctx, u.ID)
	if err == nil && len(views) > 0 {
		return true
	}
	pages, err := b.pagesFor(ctx, u)
	return err == nil && len(pages) > 0
}

// OnCommand answers /services with the person's menu; false (the bot's help) for someone it does not know.
func (b *ModuleActionsBot) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if b.RT.I18n == nil {
		return false, nil
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := b.loc(ctx, u)
	text, kb, err := b.menu(ctx, u, loc)
	if err != nil {
		return false, err
	}
	ms, err := b.Messengers.Get(messenger)
	if err != nil {
		return false, err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, OutMessage{Text: text, Keyboard: kb})
	return err == nil, err
}

// BusyText shows "⏳ Opening…" while an action runs; a press that only changes the menu shows none.
func (b *ModuleActionsBot) BusyText(ctx context.Context, messenger, fromExternalID, data string) string {
	code, name, yes, ok := parseActionButton(data)
	if !ok || code == "" || b.RT.I18n == nil {
		return ""
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if err != nil {
		return ""
	}
	m, err := b.RT.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return ""
	}
	a, found := m.Manifest.Action(name)
	if !found || (a.Confirm && !yes) {
		return ""
	}
	loc := b.loc(ctx, u)
	return b.RT.I18n.T(loc, "bot.actions.busy", map[string]any{"Action": moduleName(a.Label, loc, a.Name)}, nil)
}

// OnButton answers a press in the menu.
func (b *ModuleActionsBot) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	code, name, yes, ok := parseActionButton(data)
	if !ok {
		return ButtonReply{}, ErrNotFound
	}
	if b.RT.I18n == nil {
		return ButtonReply{Keep: true}, nil
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	loc := b.loc(ctx, u)
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.actions."+key, data, nil) }
	withMenu := func(line string) (ButtonReply, error) {
		text, kb, err := b.menu(ctx, u, loc)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if line != "" {
			text = line + "\n\n" + text
		}
		return ButtonReply{Text: text, Keyboard: kb}, nil
	}
	if code == "" {
		return withMenu("")
	}
	views, err := b.RT.BotActionsFor(ctx, u.ID)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	var view *ModuleActionView
	for i := range views {
		if views[i].Module == code && views[i].Name == name {
			view = &views[i]
		}
	}
	if view == nil {
		// A stale menu or a forged press: say why, without running anything.
		m, err := b.RT.R.InstalledModules.Get(ctx, code)
		if errors.Is(err, ErrNotFound) {
			return withMenu(t("gone", nil))
		} else if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if _, found := m.Manifest.Action(name); !found || !m.Running() || m.ActionOff(name) {
			return withMenu(t("gone", nil))
		}
		if err := b.RT.auditAction(ctx, code, name, u.ID, ActionSurfaceBot, ActionResultForbidden); err != nil {
			return ButtonReply{Keep: true}, err
		}
		return withMenu(t("noAccess", nil))
	}
	label := moduleName(view.Label, loc, view.Name)
	if view.Confirm && !yes {
		return ButtonReply{Text: t("confirm", map[string]any{"Action": label, "Module": moduleName(view.ModuleName, loc, code)}),
			Keyboard: [][]LinkButton{{
				{Text: t("yes", nil), Data: ActionButtonPrefix + code + ":" + name + ":y"},
				{Text: t("no", nil), Data: ActionButtonPrefix},
			}}}, nil
	}
	res, err := b.RT.RunAction(ctx, code, name, u.ID, ActionSurfaceBot)
	switch {
	case errors.Is(err, ErrActionForbidden):
		return withMenu(t("noAccess", nil))
	case errors.Is(err, ErrActionUnavailable):
		return withMenu(t("gone", nil))
	case err != nil:
		return ButtonReply{Keep: true}, err
	}
	return withMenu(actionLine(t, label, res))
}

// actionLine is what the person reads of an action's result.
func actionLine(t func(string, map[string]any) string, label string, res ModuleActionResult) string {
	switch res.Error {
	case "":
	case "cooldown":
		return t("cooldown", map[string]any{"Action": label, "Wait": res.Wait})
	case "limited":
		return t("limited", nil)
	default: // failed, timeout
		return t("failed", map[string]any{"Action": label})
	}
	text := res.Text
	if text == "" {
		text = t("done", nil)
	}
	if !res.OK {
		return "⚠️ " + label + ": " + text
	}
	return "✅ " + label + ": " + text
}

// menu is the text and buttons of a person's menu: each module's actions under its name and current state.
func (b *ModuleActionsBot) menu(ctx context.Context, u User, loc string) (string, [][]LinkButton, error) {
	views, err := b.RT.BotActionsFor(ctx, u.ID)
	if err != nil {
		return "", nil, err
	}
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.actions."+key, data, nil) }
	pageLines, pageKeys, err := b.pagesMenu(ctx, u, loc)
	if err != nil {
		return "", nil, err
	}
	if len(views) == 0 && len(pageKeys) == 0 {
		return t("none", nil), [][]LinkButton{}, nil
	}
	lines := pageLines
	kb := pageKeys
	if len(views) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, t("title", nil))
	}
	last := ""
	for _, v := range views {
		if v.Module != last {
			last = v.Module
			name := moduleName(v.ModuleName, loc, v.Module)
			if v.State != "" {
				lines = append(lines, t("moduleState", map[string]any{"Module": name, "State": v.State}))
			} else {
				lines = append(lines, "• "+name)
			}
			kb = append(kb, []LinkButton{})
		}
		row := &kb[len(kb)-1]
		if len(*row) == 2 {
			kb = append(kb, []LinkButton{})
			row = &kb[len(kb)-1]
		}
		*row = append(*row, LinkButton{Text: moduleName(v.Label, loc, v.Name), Data: ActionButtonPrefix + v.Module + ":" + v.Name})
	}
	kb = append(kb, []LinkButton{{Text: t("refresh", nil), Data: ActionButtonPrefix}})
	return strings.Join(lines, "\n"), kb, nil
}

func (b *ModuleActionsBot) user(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := b.RT.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return b.RT.R.Users.Get(ctx, ch.UserID)
}

func (b *ModuleActionsBot) loc(ctx context.Context, u User) string {
	site := ""
	if b.RT.DefaultLocale != nil {
		site = b.RT.DefaultLocale(ctx)
	}
	return b.RT.I18n.Pick(u.Locale, site)
}

// parseActionButton reads a menu button's data: an empty code is the menu itself.
func parseActionButton(data string) (code, name string, yes, ok bool) {
	rest, ok := strings.CutPrefix(data, ActionButtonPrefix)
	if !ok {
		return "", "", false, false
	}
	if rest == "" {
		return "", "", false, true
	}
	parts := strings.Split(rest, ":")
	switch {
	case len(parts) == 2:
		return parts[0], parts[1], false, true
	case len(parts) == 3 && parts[2] == "y":
		return parts[0], parts[1], true, true
	}
	return "", "", false, false
}
