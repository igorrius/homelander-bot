package mcpserver

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type (
	labelOut struct {
		ID            int64    `json:"id"`
		Name          string   `json:"name"`
		Description   string   `json:"description,omitempty"`
		Chats         []int64  `json:"chat_ids" jsonschema:"the chats the label hangs on (ids from chat_list)"`
		Topics        []int64  `json:"topic_ids" jsonschema:"the forum topics the label hangs on"`
		Users         int      `json:"users" jsonschema:"how many people get the label's messages privately (set in the panel)"`
		UsedByNotices []string `json:"used_by_notices" jsonschema:"the kinds of the system's own notices that go to this label (see notices in label_list)"`
		StatusID      int64    `json:"status_id,omitempty" jsonschema:"set on a label the system keeps for a residency status (ids from status_list): it goes to exactly the people with a residency of that status and is named after it. It cannot be renamed or deleted; hang it on chats and topics freely. Turn it off with status_save auto_label=false. Never a target of the system's notices."`
		RoleID        int64    `json:"role_id,omitempty" jsonschema:"set on a label the system keeps for a role (ids from role_list): it goes to exactly the role's active holders and is named after it. Never a target of the system's notices."`
	}
	labelListOut struct {
		Labels  []labelOut                `json:"labels"`
		Notices map[string]noticeRouteOut `json:"notices" jsonschema:"where each kind of the system's own notices goes: applications (a new resident's application), consent (someone withdrew or let expire a consent the community can't do without, such as membership), modules (an installed module was paused or an action keeps failing)"`
	}
	noticeRouteOut struct {
		To       string  `json:"to" jsonschema:"off, admins (privately to every active admin) or labels"`
		LabelIDs []int64 `json:"label_ids" jsonschema:"the labels whose chats, topics and people get it (to=labels)"`
	}
	labelSaveIn struct {
		ID          int64   `json:"id,omitempty" jsonschema:"omit to create a label"`
		Name        string  `json:"name,omitempty" jsonschema:"up to 40 characters, unique; required for a new label"`
		Description *string `json:"description,omitempty" jsonschema:"up to 200 characters"`
	}
	labelIDIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin (up to 500 characters)"`
	}
	labelDeleteOut struct {
		Proposal proposalRef `json:"proposal"`
	}
	notificationsIn struct {
		Notice   string  `json:"notice" jsonschema:"the kind of notice: applications, consent or modules"`
		To       string  `json:"to" jsonschema:"off, admins (privately to every active admin) or labels"`
		LabelIDs []int64 `json:"label_ids,omitempty" jsonschema:"the labels whose chats, topics and people get it; required for to=labels. Not a label with status_id or role_id (refused: kept_label), since whoever gives the role or changes a residency would choose who gets the notices"`
	}
	topicOut struct {
		ID       int64   `json:"id"`
		Title    string  `json:"title"`
		Gone     bool    `json:"gone" jsonschema:"the topic was deleted in the messenger"`
		LabelIDs []int64 `json:"label_ids"`
	}
	chatOut struct {
		ID          int64      `json:"id"`
		Messenger   string     `json:"messenger"`
		Kind        string     `json:"kind" jsonschema:"group, supergroup or channel"`
		Title       string     `json:"title"`
		IsForum     bool       `json:"is_forum"`
		State       string     `json:"state" jsonschema:"new (waits for an admin: accept it or the bot leaves after a grace period), accepted (gets messages) or left"`
		BotStatus   string     `json:"bot_status" jsonschema:"member, administrator, restricted or unknown"`
		CanSend     bool       `json:"can_send"`
		CanRestrict bool       `json:"can_restrict" jsonschema:"the bot may mute and ban members (penalties need it)"`
		CanDelete   bool       `json:"can_delete" jsonschema:"the bot may delete members' messages"`
		Muted       bool       `json:"muted" jsonschema:"the bot sends nothing here; it still moderates"`
		LabelIDs    []int64    `json:"label_ids"`
		Topics      []topicOut `json:"topics"`
	}
	chatListOut struct {
		Chats []chatOut `json:"chats"`
	}
	chatIn struct {
		ID int64 `json:"id"`
	}
	chatMuteIn struct {
		ID    int64 `json:"id"`
		Muted bool  `json:"muted"`
	}
	chatLeaveIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin (up to 500 characters)"`
	}
	chatLabelsIn struct {
		ChatID   int64   `json:"chat_id"`
		TopicID  int64   `json:"topic_id,omitempty" jsonschema:"a forum topic of the chat; omit for the chat itself (its General topic)"`
		LabelIDs []int64 `json:"label_ids" jsonschema:"the full new list of labels; [] removes all"`
	}
	chatOneOut struct {
		Chat     *chatOut     `json:"chat,omitempty"`
		Proposal *proposalRef `json:"proposal,omitempty"`
	}
	moduleCodeIn struct {
		Code string `json:"code"`
	}
	moduleSettingsOut struct {
		Code     string         `json:"code"`
		About    string         `json:"about" jsonschema:"what each setting means"`
		Settings map[string]any `json:"settings"`
	}
	moduleSettingsIn struct {
		Code     string         `json:"code"`
		Settings map[string]any `json:"settings" jsonschema:"the settings to change, by the names module_settings_get shows; others stay"`
	}
)

// moduleSettings reads and saves one module's settings.
type moduleSettings struct {
	about string
	get   func(ctx context.Context) (any, error)
	// save decodes the merged settings and stores them.
	save func(ctx context.Context, raw []byte, a domain.Actor) (any, error)
}

func settingsOf[S any](get func(context.Context) (S, error), save func(context.Context, S, domain.Actor) (S, error), about string) moduleSettings {
	return moduleSettings{about: about,
		get: func(ctx context.Context) (any, error) { return get(ctx) },
		save: func(ctx context.Context, raw []byte, a domain.Actor) (any, error) {
			var s S
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, inputError("settings: %v", err)
			}
			return save(ctx, s, a)
		}}
}

// moduleSettingsTable is the modules that have settings, by code.
func (t tools) moduleSettingsTable() map[string]moduleSettings {
	d, out := t.d, map[string]moduleSettings{}
	if d.Feed != nil {
		out[domain.FeedCode] = settingsOf(d.Feed.Settings, d.Feed.SaveSettings,
			"defaultLabelIds: labels (ids from label_list) ticked in \"Also post to\" of a new post.")
	}
	if d.Penalties != nil {
		out[domain.PenaltiesCode] = settingsOf(d.Penalties.Settings, d.Penalties.SaveSettings,
			"notifyPerson: the punished person gets a private notice. quickDurations: 1–6 durations offered as one click, such as \"1h\", \"1d\", \"7d\" (m, h, d, w). appealsTo: \"admins\" (every admin privately) or \"labels\" (the places of appealLabelIds, then required).")
	}
	if d.SimplePages != nil {
		out[domain.PagesCode] = settingsOf(d.SimplePages.Settings, d.SimplePages.SaveSettings,
			"defaultRulesPageId: the page (id from simple_page_list) the bot cites as the house chat rules; null: none. rulesOverrides: [{chatId, topicId (null: the whole chat), pageId}] give a chat or a forum topic its own rules page.")
	}
	if d.Projects != nil {
		out[domain.ProjectsCode] = settingsOf(d.Projects.Settings, d.Projects.SaveSettings,
			"currency: the three-letter code (ISO 4217) of project collections, such as \"EUR\". balanceAllowed (default false): "+
				"projects may show their balance (collected − spent) to residents, on the site and in the chats, each with its own "+
				"\"Show the balance\" switch; off, only the team and admins see a balance. Send both fields.")
	}
	if d.Doors != nil {
		out[domain.DoorbellCode] = settingsOf(d.Doors.Settings, d.Doors.SaveSettings,
			"callsPerDay (1–500, default 30): how many rings of flats one visitor may make in a day.")
	}
	if d.Pets != nil {
		out[domain.PetsCode] = settingsOf(d.Pets.Settings, d.Pets.SaveSettings,
			"qrCalls (default true): residents may make a QR code for their pet's tag, by which anyone who shares their phone with the bot may call them. personPerDay (1–100): calls one person may make a day. waitMinutes (1–1440): after this long without an answer the finder is told, and a photo of an animal without a tag goes to announceLabelId. announceLabelId (0: off): a label whose chats and forum topics (and people) get that photo and the finder's note, no names. callHours (1–72): how long a call may be answered. Send all fields.")
	}
	if d.Vehicles != nil {
		out[domain.VehiclesCode] = settingsOf(d.Vehicles.Settings, d.Vehicles.SaveSettings,
			"callsPerHour, callsPerDay: calls one person may make (0: no limit). samePlateMinutes: the same person can't call the same plate again sooner. callMinutes (5–1440): how long owners may answer a call. escalateTo: \"admins\", \"label\" (the people with escalateLabelId, from label_list; never its chats) or \"none\": who hears, privately, about a call nobody answered in escalateAfterMinutes, one an owner can't come to, or spam. announceLabelId (0: off): a label whose chats and forum topics (and people) get a public post, the plate and reason only, about a call nobody answered in escalateAfterMinutes; separate from escalateTo. "+
				"qrCalls (default false): residents may print a QR code for their car, by which anyone from outside who shares their phone with the bot may call them; such calls are never escalated or announced. qrCallerPerDay (1–100) and qrCarPerDay (1–1000): how many calls a day one outsider may make and one car may get this way. Send all fields.")
	}
	return out
}

func toChat(v domain.ChatView) chatOut {
	o := chatOut{ID: v.ID, Messenger: v.Messenger, Kind: v.Kind, Title: v.Title, IsForum: v.IsForum, State: string(v.State),
		BotStatus: v.BotStatus, CanSend: v.CanSend, CanRestrict: v.CanRestrict, CanDelete: v.CanDelete, Muted: v.Muted,
		LabelIDs: nonNil(v.LabelIDs), Topics: make([]topicOut, 0, len(v.Topics))}
	for _, tp := range v.Topics {
		o.Topics = append(o.Topics, topicOut{ID: tp.ID, Title: tp.Title, Gone: tp.Gone, LabelIDs: nonNil(tp.LabelIDs)})
	}
	return o
}

func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func (t tools) chat(ctx context.Context, id int64) (chatOut, error) {
	list, err := t.d.Chats.List(ctx)
	if err != nil {
		return chatOut{}, err
	}
	i := slices.IndexFunc(list, func(c domain.ChatView) bool { return c.ID == id })
	if i < 0 {
		return chatOut{}, domain.ErrNotFound
	}
	return toChat(list[i]), nil
}

func (t tools) addCommunity(s *mcp.Server) {
	d := t.d
	if d.Labels != nil {
		t.addLabels(s)
	}
	if d.Chats != nil && d.Labels != nil {
		t.addChats(s)
	}
	table := t.moduleSettingsTable()
	if len(table) == 0 && d.Runtime == nil {
		return
	}
	codes := make([]string, 0, len(table))
	for c := range table {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	which := "Built-in modules with settings: " + strings.Join(codes, ", ") + "."
	if d.Runtime != nil {
		which += " An installed module's code (module_list) works too."
	}
	find := func(ctx context.Context, code string) (moduleSettings, error) {
		if m, ok := table[code]; ok {
			return m, nil
		}
		if d.Runtime != nil {
			if m, err := d.Runtime.Get(ctx, code); err == nil && len(m.Manifest.Settings.Fields) > 0 {
				return t.installedSettings(m), nil
			} else if err != nil && !isNotFound(err) {
				return moduleSettings{}, err
			}
		}
		return moduleSettings{}, inputError("module %q has no settings; %s", code, which)
	}
	mcp.AddTool(s, &mcp.Tool{Name: "module_settings_get", Description: "Read a module's settings and what each means. " + which},
		handler(t, func(ctx context.Context, _ domain.Actor, in moduleCodeIn) (moduleSettingsOut, error) {
			m, err := find(ctx, in.Code)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			v, err := m.get(ctx)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			return moduleSettingsOut{Code: in.Code, About: m.about, Settings: asMap(v)}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_settings_save", Description: "Change a module's settings: only the settings given change (null: back to the default). A built-in module must be on; an installed one's secret settings are filled only in the panel. " + which},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleSettingsIn) (moduleSettingsOut, error) {
			m, err := find(ctx, in.Code)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			cur, err := m.get(ctx)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			merged := asMap(cur)
			for k, v := range in.Settings {
				if _, known := merged[k]; !known {
					return moduleSettingsOut{}, inputError("settings: %q is not a setting of %s; read module_settings_get", k, in.Code)
				}
				merged[k] = v
			}
			raw, err := json.Marshal(merged)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			v, err := m.save(ctx, raw, a)
			if err != nil {
				return moduleSettingsOut{}, err
			}
			return moduleSettingsOut{Code: in.Code, About: m.about, Settings: asMap(v)}, nil
		}))
}

// installedSettings reads and saves the settings of a module an admin installed, by the module's own schema. Its secrets
// are never shown and never taken: a secret given to an agent would stay in its chat.
func (t tools) installedSettings(m domain.InstalledModule) moduleSettings {
	fields := m.Manifest.Settings.Fields
	shown := func(m domain.InstalledModule) map[string]any {
		out := asMap(hideSecrets(m))
		for _, f := range fields {
			if _, ok := out[f.Key]; !ok {
				out[f.Key] = nil
			}
		}
		return out
	}
	return moduleSettings{about: aboutFields(fields),
		get: func(context.Context) (any, error) { return shown(m), nil },
		save: func(ctx context.Context, raw []byte, a domain.Actor) (any, error) {
			in := map[string]any{}
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, inputError("settings: %v", err)
			}
			for _, f := range fields {
				if f.Type != domain.SettingSecret {
					continue
				}
				if v := in[f.Key]; v != nil && v != maskedValue {
					return nil, inputError("settings: %q is a secret; an admin fills it in the panel, on the module's page", f.Key)
				}
				delete(in, f.Key)
			}
			raw, err := json.Marshal(in)
			if err != nil {
				return nil, err
			}
			saved, err := t.d.Runtime.SaveSettings(ctx, m.Manifest.Code, raw, a)
			if err != nil {
				return nil, err
			}
			next := m
			next.Settings = saved
			return shown(next), nil
		}}
}

// aboutFields says what each setting of an installed module is: its key, type, choices, label and help.
func aboutFields(fields []domain.ModuleSettingField) string {
	lines := make([]string, 0, len(fields))
	for _, f := range fields {
		kind := f.Type
		if f.Required {
			kind += ", required"
		}
		if len(f.Options) > 0 {
			values := make([]string, len(f.Options))
			for i, o := range f.Options {
				values[i] = o.Value
			}
			kind += ": " + strings.Join(values, " | ")
		}
		line := f.Key + " (" + kind + ") " + anyText(f.Label)
		if h := anyText(f.Help); h != "" {
			line += ". " + h
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n") + "\nThe value of each type is described in module_guide, Settings; chat ids are in chat_list, label ids in label_list."
}

// anyText is a text by language in English, else in the first language it has.
func anyText(m map[string]string) string {
	if s := m["en"]; s != "" {
		return s
	}
	for _, l := range slices.Sorted(maps.Keys(m)) {
		if m[l] != "" {
			return m[l]
		}
	}
	return ""
}

// asMap turns settings into their JSON object.
func asMap(v any) map[string]any {
	out := map[string]any{}
	raw, _ := json.Marshal(v)
	_ = json.Unmarshal(raw, &out)
	return out
}

func (t tools) addLabels(s *mcp.Server) {
	d := t.d
	list := func(ctx context.Context) (labelListOut, error) {
		views, err := d.Labels.List(ctx)
		if err != nil {
			return labelListOut{}, err
		}
		n, err := d.Labels.Notifications(ctx)
		if err != nil {
			return labelListOut{}, err
		}
		out := labelListOut{Labels: make([]labelOut, 0, len(views)), Notices: map[string]noticeRouteOut{}}
		for kind, r := range n.All() {
			out.Notices[kind] = noticeRouteOut{To: r.To, LabelIDs: r.LabelIDs}
		}
		for _, v := range views {
			l := labelOut{ID: v.ID, Name: v.Name, Description: v.Description, Chats: []int64{}, Topics: []int64{},
				Users: len(v.Users), UsedByNotices: v.UsedByNotices}
			if l.UsedByNotices == nil {
				l.UsedByNotices = []string{}
			}
			if v.RoleID != nil {
				l.RoleID = *v.RoleID
			}
			if v.StatusID != nil {
				l.StatusID = *v.StatusID
			}
			for _, tg := range v.Targets {
				switch tg.Type {
				case domain.TargetChat:
					l.Chats = append(l.Chats, tg.ID)
				case domain.TargetTopic:
					l.Topics = append(l.Topics, tg.ID)
				}
			}
			out.Labels = append(out.Labels, l)
		}
		return out, nil
	}
	mcp.AddTool(s, &mcp.Tool{Name: "label_list", Description: "List the labels: a message sent to a label reaches every accepted chat and topic carrying it (and people who get it privately). Labels with status_id are kept by the system, one per residency status: send to one to reach, say, every owner. Also where notices about new residents' applications go."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (labelListOut, error) { return list(ctx) }))

	mcp.AddTool(s, &mcp.Tool{Name: "label_save", Description: "Create a label (omit id; name required) or rename or re-describe one (a label with status_id is named after its residency status: only its description changes). Hang labels on chats and topics with chat_set_labels."},
		handler(t, func(ctx context.Context, a domain.Actor, in labelSaveIn) (labelOut, error) {
			name, desc := in.Name, ""
			if in.ID != 0 {
				cur, err := d.Labels.R.Labels.Get(ctx, in.ID)
				if err != nil {
					return labelOut{}, err
				}
				desc = cur.Description
				if name == "" {
					name = cur.Name
				}
			}
			if in.Description != nil {
				desc = *in.Description
			}
			var l domain.Label
			var err error
			if in.ID == 0 {
				l, err = d.Labels.Create(ctx, name, desc, a)
			} else {
				l, err = d.Labels.Update(ctx, in.ID, name, desc, a)
			}
			if err != nil {
				return labelOut{}, err
			}
			all, err := list(ctx)
			for _, x := range all.Labels {
				if x.ID == l.ID {
					return x, err
				}
			}
			return labelOut{ID: l.ID, Name: l.Name, Description: l.Description, Chats: []int64{}, Topics: []int64{}}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "label_delete", Description: "Ask to delete a label. Nothing changes yet: messages would stop reaching its chats, so it is a proposal an admin applies in the panel; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in labelIDIn) (labelDeleteOut, error) {
			if l, err := d.Labels.R.Labels.Get(ctx, in.ID); err != nil {
				return labelDeleteOut{}, err
			} else if l.Managed() {
				return labelDeleteOut{}, domain.ErrManagedLabel
			}
			p, err := t.propose(ctx, domain.ProposalLabelDelete, domain.LabelAuditTarget(in.ID), domain.LabelDeletePayload{LabelID: in.ID}, in.Note, a)
			return labelDeleteOut{Proposal: p}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "notifications_save", Description: "Choose where one kind of the system's own notices goes: off, privately to every active admin, or to the chats, topics and people of some labels. Other kinds keep their route; see notices in label_list."},
		handler(t, func(ctx context.Context, a domain.Actor, in notificationsIn) (labelListOut, error) {
			n := domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
				in.Notice: {To: in.To, LabelIDs: in.LabelIDs}}}
			if err := d.Labels.SaveNotifications(ctx, n, a); err != nil {
				return labelListOut{}, err
			}
			return list(ctx)
		}))
}

func (t tools) addChats(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "chat_list", Description: "List the chats and channels the bot is or was in, with their forum topics and labels. You never see messages or members."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (chatListOut, error) {
			list, err := d.Chats.List(ctx)
			out := chatListOut{Chats: make([]chatOut, 0, len(list))}
			for _, c := range list {
				out.Chats = append(out.Chats, toChat(c))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "chat_accept", Description: "Accept a new chat: it starts getting messages for its labels. A new chat nobody accepts is left after a grace period."},
		handler(t, func(ctx context.Context, a domain.Actor, in chatIn) (chatOneOut, error) {
			if err := d.Chats.Accept(ctx, in.ID, a); err != nil {
				return chatOneOut{}, err
			}
			c, err := t.chat(ctx, in.ID)
			return chatOneOut{Chat: &c}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "chat_mute", Description: "Mute a chat (the bot sends nothing there but still moderates) or unmute it."},
		handler(t, func(ctx context.Context, a domain.Actor, in chatMuteIn) (chatOneOut, error) {
			if err := d.Chats.SetMuted(ctx, in.ID, in.Muted, a); err != nil {
				return chatOneOut{}, err
			}
			c, err := t.chat(ctx, in.ID)
			return chatOneOut{Chat: &c}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "chat_set_labels", Description: "Set the labels of a chat or of one of its forum topics (the full list)."},
		handler(t, func(ctx context.Context, a domain.Actor, in chatLabelsIn) (chatOneOut, error) {
			target := domain.LabelTarget{Type: domain.TargetChat, ID: in.ChatID}
			if in.TopicID != 0 {
				tp, err := d.Chats.R.Topics.Get(ctx, in.TopicID)
				if err != nil {
					return chatOneOut{}, err
				}
				if tp.ChatID != in.ChatID {
					return chatOneOut{}, inputError("topic %d is not in chat %d", in.TopicID, in.ChatID)
				}
				target = domain.LabelTarget{Type: domain.TargetTopic, ID: in.TopicID}
			}
			if err := d.Labels.SetLabels(ctx, target, in.LabelIDs, a); err != nil {
				return chatOneOut{}, err
			}
			c, err := t.chat(ctx, in.ChatID)
			return chatOneOut{Chat: &c}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "chat_leave", Description: "Ask the bot to leave a chat. Nothing changes yet: it cannot be undone from here, so it is a proposal an admin applies in the panel; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in chatLeaveIn) (chatOneOut, error) {
			p, err := t.propose(ctx, domain.ProposalChatLeave, domain.ChatTarget(in.ID), domain.ChatLeavePayload{ChatID: in.ID}, in.Note, a)
			return chatOneOut{Proposal: &p}, err
		}))
}
