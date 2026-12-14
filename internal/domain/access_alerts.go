package domain

import (
	"context"
	"fmt"
	"strings"
)

// AccessAlerts tells every active Administrator, privately in the bot, when someone gets or loses power over the
// system: Administrator given or taken, a risky permission added to a role, an agent proposing wider rights, an MCP
// agent, a service account or its new token. A hijacked account that hands out access is then seen at once by the other administrators. Other roles
// are given quietly (an audit entry only). A nil *AccessAlerts tells nobody.
type AccessAlerts struct {
	R             Repos
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
}

// Access alert kinds; each is the i18n key bot.access.<kind>.
const (
	AlertAdminGranted = "adminGranted"
	AlertAdminRemoved = "adminRemoved"
	// AlertRiskPermission: a risky permission was added to a role (the role editor, stage 2); the subject names the
	// role and the permission.
	AlertRiskPermission = "riskPermissionAdded"
	AlertMCPGranted     = "mcpGranted"
	AlertMCPConnected   = "mcpConnected"
	AlertServiceCreated = "serviceCreated"
	AlertServiceToken   = "serviceToken"
	// AlertAgentRoleProposal: an agent proposes wider rights (a role.save widening a role in use, or a role.assign);
	// the subject is the proposal's summary.
	AlertAgentRoleProposal = "agentRoleProposal"
)

// AccessOrigin is the outbox origin of access alerts to one admin.
func AccessOrigin(userID int64) string { return fmt.Sprintf("access:%d", userID) }

// personName is a user's name, or their phone when they have none.
func personName(u User) string {
	if n := strings.TrimSpace(u.FirstName + " " + u.LastName); n != "" {
		return n
	}
	return u.Phone
}

// Tell queues the alert kind to every active Administrator. Subject is who got the
// access (a person's or a service account's name); the actor is named too.
func (a *AccessAlerts) Tell(ctx context.Context, kind, subject string, actor Actor) error {
	if a == nil || a.Notifier == nil || a.I18n == nil {
		return nil
	}
	by := ""
	if actor.UserID != nil {
		if u, err := a.R.Users.Get(ctx, *actor.UserID); err == nil {
			by = personName(u)
		}
	}
	active := StatusActive
	admins, _, err := a.R.Users.List(ctx, UserFilter{RoleKey: RoleKeyAdmin, Status: &active})
	if err != nil {
		return err
	}
	for _, u := range admins {
		loc := u.Locale
		if loc == "" && a.DefaultLocale != nil {
			loc = a.DefaultLocale(ctx)
		}
		data := map[string]any{"Subject": subject, "By": by}
		if by == "" {
			data["By"] = a.I18n.T(loc, "bot.access.system", nil, nil)
		}
		text := a.I18n.T(loc, "bot.access."+kind, data, nil) + "\n" + a.I18n.T(loc, "bot.access.footer", nil, nil)
		if _, err := a.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: text}, AccessOrigin(u.ID)); err != nil {
			return err
		}
	}
	return nil
}
