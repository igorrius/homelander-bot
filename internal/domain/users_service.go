package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// Repos bundles the repositories services use.
type Repos struct {
	Tx            storage.TxRunner
	Users         UserRepo
	Roles         RoleRepo
	Channels      ChannelRepo
	Houses        HouseRepo
	Statuses      StatusRepo
	Residencies   ResidencyRepo
	Premises      PremiseRepo
	Entrances     EntranceRepo
	Codes         CodeRepo
	Sessions      SessionRepo
	Site          SiteRepo
	Audit         AuditRepo
	Chats         ChatRepo
	Topics        TopicRepo
	Labels        LabelRepo
	Outbox        OutboxRepo
	Data          DataRepo
	Pages         PageRepo
	RegTokens     RegTokenRepo
	Notifications NotificationRepo
	MCP           MCPRepo
	Proposals     ProposalRepo
	LoginLinks    LoginLinkRepo
	Modules       ModuleRepo
	Feed          FeedRepo
	Backups       BackupRepo
	Penalties     PenaltyRepo
	// PenaltyAppeals are the appeals against penalties.
	PenaltyAppeals PenaltyAppealRepo
	SimplePages    SimplePageRepo
	// Pins are the messages the bot pinned.
	Pins PinRepo
	// Polls are the polls module's polls, ballots and messages.
	Polls PollRepo
	// Questionnaires are the questionnaires module's forms and responses.
	Questionnaires QuestionnaireRepo
	// QuestionnaireFiles are the photos and files of questionnaire answers.
	QuestionnaireFiles QFileRepo
	// Files is the core's one file store (#499): photos and PDFs by their owner (modules first).
	Files FileRepo
	// Property is the property module's owners, records and documents.
	Property PropertyRepo
	// Projects are the projects module's projects, stages and teams.
	Projects ProjectRepo
	// Contributions are the projects module's contributions to collections.
	Contributions ContributionRepo
	// Expenses are the projects module's expenses and files.
	Expenses ExpenseRepo
	// Estimates are the projects module's estimates.
	Estimates EstimateRepo
	// Privacy holds the personal data rules, the consent texts and the consent log.
	Privacy PrivacyRepo
	// ReportCards are the report cards the bot posted in chats.
	ReportCards ReportCardRepo
	// InstalledModules are the modules a model builds: code, queue and log.
	InstalledModules InstalledModuleRepo
	// ServiceAccounts are outside systems that call module webhooks.
	ServiceAccounts ServiceAccountRepo
	// LanguagePacks are interface languages added without a release.
	LanguagePacks LanguagePackRepo
	// Vehicles are the vehicles module's cars.
	Vehicles VehicleRepo
	// Pets and PetCalls are the pets module's register and the calls about found animals.
	Pets     PetRepo
	PetCalls PetCallRepo
	// VehicleCalls are the vehicles module's "call the owner".
	VehicleCalls VehicleCallRepo
	// Outsiders are the people from outside who called by a car's QR code or rang at a door.
	Outsiders OutsiderRepo
	// Library holds the Documents module's sections and documents.
	Library DocumentLibraryRepo
	// QRPoints are the places with a printed code; DoorCalls the rings made there.
	QRPoints  QRPointRepo
	DoorCalls DoorCallRepo
	// SignTemplates are the community's own designs of printed signs.
	SignTemplates SignTemplateRepo
	// Life counts chat messages by day and reads the numbers of the Overview's "Community life".
	Life CommunityLifeRepo
	// ResidentList is the admins' list of residents' phones that approves applications (and the application
	// settings); nil: none.
	ResidentList ResidentListRepo
	// Requests are the requests module's catalog, requests, timelines and files.
	Requests RequestRepo
	// Signatures stores the documents for signature (#464).
	Signatures SignRepo
	// Meetings are the general meetings, their questions and voters (#109).
	Meetings MeetingRepo
	// Fields are the custom fields admins define and their values (#382).
	Fields FieldRepo
	// JoinRequests are the pending requests to join accepted chats (#389); nil: none are kept.
	JoinRequests JoinRequestRepo
	// Invitations are the invitations administrators make for people who aren't residents (roles and access §6).
	Invitations InvitationRepo
	// GuestPasses are the guest passes and their types (#412).
	GuestPasses GuestPassRepo
	// Menus is the queue of per-person bot menus to set or delete (roles and access §7); nil: none are kept.
	Menus MenuQueueRepo
	// PageKeys are what the keys under module pages in the bot do (module pages); nil: pages are not in the bot.
	PageKeys PageKeyRepo
	// Merger moves a person's records between accounts (#497); nil: no merging.
	Merger UserMerger
	// PersonNotes are the staff notes about people (people.notes); nil: none are kept.
	PersonNotes PersonNoteRepo
	// OwnerTaxIDs are owners' taxpayer numbers (property.sensitive).
	OwnerTaxIDs OwnerTaxIDRepo
}

// ViaMCP is Actor.Via for writes made by an agent through MCP.
const ViaMCP = "mcp"

// Actor is who makes a change: a signed-in user, or nobody (the public, the bot).
type Actor struct {
	UserID *int64
	IP     string
	// Via is how the user acted when not through the panel ("mcp"), with the
	// agent's client name in Client.
	Via    string
	Client string
	// GrantID is the agent's connection when Via is "mcp".
	GrantID int64
	// Service is the code of a module acting by itself (its service account).
	Service string
}

// AuditDetails returns d with "via" and "client" added when the actor acted
// through an agent; d is not changed.
func (a Actor) AuditDetails(d map[string]any) map[string]any {
	if a.Via == "" {
		return d
	}
	out := make(map[string]any, len(d)+2)
	for k, v := range d {
		out[k] = v
	}
	out["via"], out["client"] = a.Via, a.Client
	if a.GrantID != 0 {
		out["grant"] = a.GrantID
	}
	return out
}

// ApplicationPremise is one premise a person applies for, with how they are
// related to it (owner, tenant, ...).
type ApplicationPremise struct {
	PremiseID int64
	StatusID  int64
}

// MaxApplicationPremises is how many premises one application may list.
const MaxApplicationPremises = 20

// Application is what a resident submits through the public registration form.
type Application struct {
	Phone     string
	FirstName string
	LastName  string
	// Premises are the premises the person lives in or uses, each with its own
	// status. Empty means the single PremiseID and StatusID below (older clients).
	Premises  []ApplicationPremise
	PremiseID int64
	StatusID  int64
	Consent   bool
	// ConsentDocumentID is the consent text the person saw; 0 takes the current one in Locale.
	ConsentDocumentID int64
	// AgeConfirmed: the person confirmed the minimum age the rules ask for.
	AgeConfirmed bool
	Locale       string
	Token        string // registration link from the bot; its proven phone replaces Phone
	// Account is the messenger account the form was opened in (a Telegram Mini
	// App); the registration link the bot issued to it stands in for Token.
	Account *MessengerAccount
	// Note is the optional "additional information" the person wrote for the admins (#407), at most
	// MaxApplicationNoteLen characters.
	Note string
}

// MaxApplicationNoteLen is how long the applicant's "additional information" may be, and MaxRejectReasonLen the
// reason an admin gives when rejecting an application (#407), in characters.
const (
	MaxApplicationNoteLen = 500
	MaxRejectReasonLen    = 500
)

// UserPatch changes the fields that are set. Roles are not fields: RoleService gives and takes them.
type UserPatch struct {
	FirstName *string
	LastName  *string
	Phone     *string
	Locale    *string
	IsMCP     *bool
}

// UserCard is everything the admin user page shows.
type UserCard struct {
	User        User
	Channels    []Channel
	Residencies []Residency
	Audit       []AuditEntry
	LabelIDs    []int64
}

// UserService manages applications, review and admin changes to users.
type UserService struct {
	R Repos
	// EraseHooks run when a person is erased, in the transaction, to wipe what modules keep about them.
	EraseHooks []func(ctx context.Context, userID int64) error
	Now        Clock
	Limits     *ratelimit.Limiter
	Region     string
	PendingCap int
	Locales    []string // supported locales; empty accepts any
	// AllLocales, when set, are the supported locales now (with language packs).
	AllLocales func() []string

	// Registration links from the bot and notices; Notifier nil sends none.
	Secret        []byte
	Notifier      *Notifier
	I18n          Translator
	PublicURL     string
	DefaultLocale func(ctx context.Context) string
	// Alerts tells the administrators about Administrator given or taken and MCP access.
	Alerts *AccessAlerts
	// Privacy records the applicant's consent; nil records none (tests of other things).
	Privacy *PrivacyService
	// Events hands core events (user.activated) to the modules once the transaction is done; may be nil.
	Events func(ctx context.Context, topic string, payload map[string]any)
	// CloseOwnerships ends a person's current ownership records on a day (the property module's
	// PropertyService.CloseOwnershipsOf); nil when there is no register.
	CloseOwnerships func(ctx context.Context, userID int64, day string, a Actor) (int, error)
	// DeclineJoinRequests declines the pending requests of a rejected applicant to join the community's groups
	// (ChatService.DeclineJoinRequestsOf, #407); nil declines none. It runs once the rejection is committed.
	DeclineJoinRequests func(ctx context.Context, userID int64, a Actor)
}

// userActivated tells the modules, once the transaction is done, that user id became an active user the bot can
// reach. Call it after the person's status and residencies are stored: the payload is read from the store.
func (s *UserService) userActivated(ctx context.Context, id int64) error {
	if err := queueMenus(ctx, s.R, id); err != nil {
		return err
	}
	return s.coreEvent(ctx, UserActivatedTopic, id)
}

// premisesChanged tells the modules, once the transaction is done, that an admin changed the premises of user id.
func (s *UserService) premisesChanged(ctx context.Context, id int64) error {
	if err := queueMenus(ctx, s.R, id); err != nil { // a resident's commands come and go with their premises
		return err
	}
	return s.coreEvent(ctx, UserPremisesChangedTopic, id)
}

// coreEvent hands a core event about user id to the modules once the transaction is done, with the person as
// stored now.
func (s *UserService) coreEvent(ctx context.Context, topic string, id int64) error {
	if s.Events == nil {
		return nil
	}
	payload, err := userActivatedPayload(ctx, s.R.Users, id)
	if err != nil {
		return err
	}
	events := s.Events
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), topic, payload) })
	return nil
}

const (
	maxNameLen    = 100
	applyLimit    = 5
	applyWindow   = time.Hour
	cardAuditSize = 20
)

func (s *UserService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action, Target: target, Details: details, IP: a.IP})
}

func checkName(v validation, field, value string) string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		v.add(field, "required")
	case utf8.RuneCountInString(value) > maxNameLen:
		v.add(field, "too_long")
	}
	return value
}

// checkResidency validates the premise and status of a residency. A person
// registering can pick only premises they can live in or use (not technical
// rooms) in a house that is not archived.
func (s *UserService) checkResidency(ctx context.Context, v validation, premiseID, statusID int64, registering bool) error {
	return s.checkResidencyAt(ctx, v, "premiseId", "statusId", premiseID, statusID, registering)
}

// checkResidencyAt is checkResidency reporting under the given field names.
func (s *UserService) checkResidencyAt(ctx context.Context, v validation, premiseField, statusField string, premiseID, statusID int64, registering bool) error {
	if registering {
		p, err := s.R.Premises.Get(ctx, premiseID)
		if err == nil && !slices.Contains(RegistrationTypes, p.Type) {
			v.add(premiseField, "invalid")
		}
	}
	return checkResidencyRules(ctx, s.R, v, premiseField, statusField, premiseID, statusID)
}

// checkResidencyRules checks the premise and status of a residency an admin gives (a residency change, an
// invitation): the premise exists and its house is not archived, the status exists and is not archived. Problems
// are reported under the given field names.
func checkResidencyRules(ctx context.Context, r Repos, v validation, premiseField, statusField string, premiseID, statusID int64) error {
	p, err := r.Premises.Get(ctx, premiseID)
	switch {
	case errors.Is(err, ErrNotFound):
		v.add(premiseField, "invalid")
	case err != nil:
		return err
	case p.HouseID != 0:
		h, err := r.Houses.Get(ctx, p.HouseID)
		if err != nil {
			return err
		}
		if h.Archived {
			v.add(premiseField, "invalid")
		}
	}
	st, err := r.Statuses.Get(ctx, statusID)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && st.Archived):
		v.add(statusField, "invalid")
	case err != nil:
		return err
	}
	return nil
}

func (s *UserService) checkLocale(v validation, locale string) {
	if all := knownLocales(s.Locales, s.AllLocales); locale != "" && len(all) > 0 && !slices.Contains(all, locale) {
		v.add("locale", "invalid")
	}
}

// Apply registers an application. A phone that already belongs to a user who
// is not rejected gets the same nil answer and changes nothing, so the form
// cannot be used to probe which numbers are registered. With a Token from the
// bot the phone is the one Telegram proved, and the account is linked.
func (s *UserService) Apply(ctx context.Context, a Application, actor Actor) error {
	if !s.Limits.Allow("apply:"+actor.IP, applyLimit, applyWindow) {
		return ErrRateLimited
	}
	v := validation{}
	var phone string
	if a.Token == "" && a.Account == nil {
		var err error
		if phone, err = NormalizePhone(a.Phone, s.Region); err != nil {
			v.add("phone", "invalid")
		}
	}
	first := checkName(v, "firstName", a.FirstName)
	last := checkName(v, "lastName", a.LastName)
	premises, err := s.checkApplicationPremises(ctx, v, a)
	if err != nil {
		return err
	}
	if !a.Consent {
		v.add("consent", "required")
	}
	if s.Privacy != nil {
		rule, _, err := s.Privacy.Rule(ctx, PurposeAccount)
		if err != nil {
			return err
		}
		if rule.NeedsConsent() && rule.MinAge > 0 && !a.AgeConfirmed {
			v.add("age", "required")
		}
	}
	s.checkLocale(v, a.Locale)
	note := strings.TrimSpace(a.Note)
	if utf8.RuneCountInString(note) > MaxApplicationNoteLen {
		v.add("note", "too_long")
	}
	if err := v.err(); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var tok *RegistrationToken
		if a.Token != "" {
			t, err := s.useToken(ctx, a.Token)
			if err != nil {
				return err
			}
			tok, phone = &t, t.Phone
		} else if a.Account != nil {
			t, err := s.useAccountToken(ctx, *a.Account)
			if err != nil {
				return err
			}
			tok, phone = &t, t.Phone
		}
		pending, err := s.R.Users.CountByStatus(ctx, StatusPendingApproval)
		if err != nil {
			return err
		}
		limit, err := s.pendingCap(ctx)
		if err != nil {
			return err
		}
		if limit > 0 && pending >= limit {
			// A phone Telegram proved that is on the resident list is let through: it will not wait.
			listed := false
			if tok != nil {
				if listed, err = s.onResidentList(ctx, phone); err != nil {
					return err
				}
			}
			if !listed {
				return ErrTryLater
			}
		}
		u, err := s.R.Users.GetByPhone(ctx, phone)
		switch {
		case err == nil && !u.MayReapply():
			return nil
		case err == nil: // a rejected person, or one who moved out, applies again: reuse the row (MovedOutAt stays
			// until the decision, so the admins see that the person is coming back)
			// RejectedAt stays too: the admins see that the person was turned down before.
			u.FirstName, u.LastName, u.Locale, u.ApplicationNote = first, last, a.Locale, note
			u.Status, u.Source = StatusPendingApproval, SourceApplication
			u.ApprovedBy, u.ApprovedAt = nil, nil
			if err := s.R.Users.Update(ctx, &u); err != nil {
				return err
			}
			old, err := s.R.Residencies.ListByUser(ctx, u.ID)
			if err != nil {
				return err
			}
			for _, r := range old {
				if err := s.R.Residencies.Delete(ctx, r.ID); err != nil {
					return err
				}
			}
		case errors.Is(err, ErrNotFound):
			u = User{Phone: phone, FirstName: first, LastName: last, Locale: a.Locale,
				Status: StatusPendingApproval, Source: SourceApplication, ApplicationNote: note}
			if err := s.R.Users.Create(ctx, &u); err != nil {
				return err
			}
		default:
			return err
		}
		rs := make([]Residency, 0, len(premises))
		ids := make([]int64, 0, len(premises))
		for _, ap := range premises {
			r := Residency{UserID: u.ID, PremiseID: ap.PremiseID, StatusID: ap.StatusID, CreatedAt: s.Now()}
			if err := s.R.Residencies.Create(ctx, &r); err != nil {
				return err
			}
			rs, ids = append(rs, r), append(ids, ap.PremiseID)
		}
		// u was read or created before its residencies were written: read it again, so what follows (the
		// auto-approval and the modules' user.activated among it) sees the person as stored.
		if u, err = s.R.Users.Get(ctx, u.ID); err != nil {
			return err
		}
		if err := s.recordConsent(ctx, u, a, actor); err != nil {
			return err
		}
		via := "site"
		if tok != nil {
			via = "bot"
			if err := s.linkFromToken(ctx, u, *tok); err != nil {
				return err
			}
		}
		details := map[string]any{"premiseId": ids[0], "via": via}
		if len(ids) > 1 {
			details["premiseIds"] = ids
		}
		if err := s.audit(ctx, actor, ActUserApplied, UserTarget(u.ID), details); err != nil {
			return err
		}
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return err
		}
		// On the resident list with the phone Telegram proved: approved now, nobody needs to look at it.
		if approved, err := s.autoApprove(ctx, u, actor, true); err != nil || approved {
			return err
		}
		return s.announceApplication(ctx, u, rs, via, pending+1)
	})
}

// checkApplicationPremises validates the premises of an application: at least
// one, at most MaxApplicationPremises, none twice. Errors of the i-th go under
// "premises.<i>.premiseId" and "premises.<i>.statusId"; an application with only
// the single PremiseID and StatusID reports under "premiseId" and "statusId".
func (s *UserService) checkApplicationPremises(ctx context.Context, v validation, a Application) ([]ApplicationPremise, error) {
	list, legacy := a.Premises, len(a.Premises) == 0
	if legacy {
		list = []ApplicationPremise{{PremiseID: a.PremiseID, StatusID: a.StatusID}}
	}
	if len(list) > MaxApplicationPremises {
		v.add("premises", "invalid")
		return nil, nil
	}
	seen := make(map[int64]bool, len(list))
	for i, ap := range list {
		pf, sf := "premiseId", "statusId"
		if !legacy {
			pre := "premises." + strconv.Itoa(i) + "."
			pf, sf = pre+"premiseId", pre+"statusId"
		}
		if seen[ap.PremiseID] {
			v.add(pf, "duplicate")
		}
		seen[ap.PremiseID] = true
		if err := s.checkResidencyAt(ctx, v, pf, sf, ap.PremiseID, ap.StatusID, true); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// useToken checks a bot registration token and marks it used.
func (s *UserService) useToken(ctx context.Context, token string) (RegistrationToken, error) {
	t, err := s.validToken(ctx, token)
	if err != nil {
		return t, err
	}
	return t, s.R.RegTokens.MarkUsed(ctx, t.ID, s.Now())
}

// useAccountToken checks the registration link the bot issued to a messenger
// account and marks it used.
func (s *UserService) useAccountToken(ctx context.Context, acct MessengerAccount) (RegistrationToken, error) {
	t, err := s.validAccountToken(ctx, acct)
	if err != nil {
		return t, err
	}
	return t, s.R.RegTokens.MarkUsed(ctx, t.ID, s.Now())
}

func (s *UserService) validAccountToken(ctx context.Context, acct MessengerAccount) (RegistrationToken, error) {
	if acct.Type == "" || acct.ExternalID == "" {
		return RegistrationToken{}, ErrTokenInvalid
	}
	t, err := s.R.RegTokens.CurrentFor(ctx, acct.Type, acct.ExternalID)
	if errors.Is(err, ErrNotFound) || (err == nil && !s.Now().Before(t.ExpiresAt)) {
		return RegistrationToken{}, ErrTokenInvalid
	}
	return t, err
}

func (s *UserService) validToken(ctx context.Context, token string) (RegistrationToken, error) {
	t, err := s.R.RegTokens.GetByHash(ctx, HashSecret(s.Secret, token))
	if errors.Is(err, ErrNotFound) || (err == nil && (t.UsedAt != nil || !s.Now().Before(t.ExpiresAt))) {
		return RegistrationToken{}, ErrTokenInvalid
	}
	return t, err
}

// CleanRegistrationTokens deletes expired registration links (and the phones
// they hold).
func (s *UserService) CleanRegistrationTokens(ctx context.Context) (int, error) {
	return s.R.RegTokens.DeleteExpiredBefore(ctx, s.Now())
}

// PrefillRegistration returns the proven phone of a valid registration link.
func (s *UserService) PrefillRegistration(ctx context.Context, token string) (string, error) {
	if token == "" || len(s.Secret) == 0 {
		return "", ErrTokenInvalid
	}
	t, err := s.validToken(ctx, token)
	return t.Phone, err
}

// PrefillForAccount returns the proven phone of the registration link the bot
// issued to a messenger account, for the form opened inside that messenger.
func (s *UserService) PrefillForAccount(ctx context.Context, acct MessengerAccount) (string, error) {
	t, err := s.validAccountToken(ctx, acct)
	return t.Phone, err
}

// linkFromToken links the account that proved the phone, re-checking the
// decision order: the account may be free or held by a rejected or erased person, and
// the applicant must not have another account of that type.
func (s *UserService) linkFromToken(ctx context.Context, u User, t RegistrationToken) error {
	acct := account{typ: t.ChannelType, externalID: t.ExternalID, chatID: t.ChatID, username: t.Username}
	held, err := s.R.Channels.GetByExternal(ctx, acct.typ, acct.externalID)
	switch {
	case err == nil:
		if held.UserID == u.ID {
			return nil
		}
		holder, err := s.R.Users.Get(ctx, held.UserID)
		if err != nil {
			return err
		}
		if !holder.FreesAccount() {
			return nil
		}
	case !errors.Is(err, ErrNotFound):
		return err
	}
	if linked, err := hasChannel(ctx, s.R, u.ID, acct.typ); err != nil || linked {
		return err
	}
	return linkAccount(ctx, s.R, s.Now, u, acct)
}

func (s *UserService) defaultLocale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return ""
}

// linkMessage puts a link under text as a button, or into the text when the
// URL is not https (Telegram refuses such buttons).
func linkMessage(text, button, url string) OutMessage {
	if strings.HasPrefix(url, "https://") {
		return OutMessage{Text: text, Buttons: []LinkButton{{Text: button, URL: url}}}
	}
	return OutMessage{Text: text + "\n" + url}
}

func (s *UserService) url(path string) string { return strings.TrimRight(s.PublicURL, "/") + path }

// announceApplication tells whoever the notification settings choose about a new application. No phone number
// goes into it: it may land in a group.
func (s *UserService) announceApplication(ctx context.Context, u User, rs []Residency, via string, pending int) error {
	origin := "application:" + strconv.FormatInt(u.ID, 10)
	return s.Notifier.Notice(ctx, NoticeApplications, func(loc string) (OutMessage, error) {
		lines := make([]string, 0, len(rs))
		var house, premise, status string
		for i, r := range rs {
			p, err := s.R.Premises.Get(ctx, r.PremiseID)
			if err != nil {
				return OutMessage{}, err
			}
			h, err := houseName(ctx, s.R, s.I18n, loc, p.HouseID)
			if err != nil {
				return OutMessage{}, err
			}
			st, err := s.R.Statuses.Get(ctx, r.StatusID)
			if err != nil {
				return OutMessage{}, err
			}
			name := st.Names[loc]
			if name == "" {
				name = st.Code
			}
			label := PremiseLabel(s.I18n, loc, p.Type, p.Number)
			if i == 0 {
				house, premise, status = h, label, name
			}
			lines = append(lines, h+", "+label+", "+name)
		}
		// House, Premise and Status are the first premise, for texts written
		// before an application could list several.
		text := s.I18n.T(loc, "notify.application.text", map[string]any{
			"Name": strings.TrimSpace(u.FirstName + " " + u.LastName), "Premises": strings.Join(lines, "\n"),
			"House": house, "Premise": premise, "Status": status,
			"Via": s.I18n.T(loc, "notify.via."+via, nil, nil), "Pending": pending}, nil)
		if u.MovedOutAt != nil {
			text += "\n" + s.I18n.T(loc, "notify.application.returning", map[string]any{"Date": u.MovedOutAt.Format(time.DateOnly)}, nil)
		}
		if u.RejectedAt != nil {
			text += "\n" + s.I18n.T(loc, "notify.application.rejectedBefore", map[string]any{"Date": u.RejectedAt.Format(time.DateOnly)}, nil)
		}
		// The note itself stays in the panel: the notice may land in a group.
		if u.ApplicationNote != "" {
			text += "\n" + s.I18n.T(loc, "notify.application.note", nil, nil)
		}
		return linkMessage(text, s.I18n.T(loc, "notify.application.button", nil, nil), s.url("/admin/applications")), nil
	}, func(userID int64) string {
		if userID == 0 {
			return origin
		}
		return origin + ":" + strconv.FormatInt(userID, 10)
	})
}

// notifyDecision tells a person with a linked messenger account how their
// application was decided; a rejection carries the admin's reason when there is one.
func (s *UserService) notifyDecision(ctx context.Context, u User, approved bool, reason string) error {
	if s.Notifier == nil {
		return nil
	}
	loc := s.I18n.Pick(u.Locale, s.defaultLocale(ctx))
	var m OutMessage
	if approved {
		m = linkMessage(s.I18n.T(loc, "notify.approved.text", nil, nil), s.I18n.T(loc, "notify.approved.button", nil, nil), s.url("/login"))
	} else {
		text := s.I18n.T(loc, "notify.rejected", nil, nil)
		if reason != "" {
			text += "\n\n" + s.I18n.T(loc, "notify.rejectedReason", map[string]any{"Reason": reason}, nil)
		}
		m = OutMessage{Text: text}
	}
	_, err := s.Notifier.SendToUser(ctx, u.ID, m, "decision:"+strconv.FormatInt(u.ID, 10))
	return err
}

func (s *UserService) review(ctx context.Context, id int64, actor Actor, approve bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > MaxRejectReasonLen {
		return &ValidationError{Fields: map[string]string{"reason": "too_long"}}
	}
	if actor.UserID != nil && *actor.UserID == id { // nobody decides their own application
		return ErrForbidden
	}
	var details map[string]any
	if reason != "" {
		details = map[string]any{"reason": reason}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		_, err = s.decideWithReason(ctx, u, actor, approve, details, true, reason)
		return err
	})
}

// decide approves or rejects the pending application of u inside the caller's
// transaction; details go to the audit entry of the decision. With notify the
// person hears the decision in the bot. Returns u as saved.
func (s *UserService) decide(ctx context.Context, u User, actor Actor, approve bool, details map[string]any, notify bool) (User, error) {
	return s.decideWithReason(ctx, u, actor, approve, details, notify, "")
}

// decideWithReason is decide with the reason of a rejection, which the person hears in the bot. A rejection also
// declines the person's pending requests to join the community's groups, once the transaction is done (#407).
func (s *UserService) decideWithReason(ctx context.Context, u User, actor Actor, approve bool, details map[string]any, notify bool, reason string) (User, error) {
	if u.Status != StatusPendingApproval {
		return u, ErrConflict
	}
	linked, err := s.hasAnyChannel(ctx, u.ID)
	if err != nil {
		return u, err
	}
	action := ActUserRejected
	now := s.Now()
	switch {
	case approve && linked: // Telegram already proved the phone: active at once
		u.MovedOutAt, u.RejectedAt = nil, nil
		u.Status, u.ApprovedBy, u.ApprovedAt, u.ActivatedAt, action = StatusActive, actor.UserID, &now, &now, ActUserApproved
	case approve:
		u.MovedOutAt, u.RejectedAt = nil, nil
		u.Status, u.ApprovedBy, u.ApprovedAt, action = StatusAwaitingActivation, actor.UserID, &now, ActUserApproved
	default:
		u.Status, u.RejectedAt = StatusRejected, &now
	}
	if err := s.R.Users.Update(ctx, &u); err != nil {
		return u, err
	}
	if err := s.audit(ctx, actor, action, UserTarget(u.ID), details); err != nil {
		return u, err
	}
	if approve && linked {
		if err := s.audit(ctx, actor, ActUserActivated, UserTarget(u.ID), nil); err != nil {
			return u, err
		}
		if err := s.userActivated(ctx, u.ID); err != nil {
			return u, err
		}
		if len(u.Roles) > 0 { // their role labels hang on active holders only
			if err := SyncRoleLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
				return u, err
			}
		}
	}
	if !approve && s.DeclineJoinRequests != nil {
		decline, id := s.DeclineJoinRequests, u.ID
		storage.AfterCommitCtx(ctx, func(ctx context.Context) { decline(context.WithoutCancel(ctx), id, actor) })
	}
	if !linked || !notify {
		return u, nil
	}
	return u, s.notifyDecision(ctx, u, approve, reason)
}

func (s *UserService) hasAnyChannel(ctx context.Context, userID int64) (bool, error) {
	chans, err := s.R.Channels.ListByUser(ctx, userID)
	return len(chans) > 0, err
}

// Approve moves an application to awaiting activation. Nobody approves or rejects their own (ErrForbidden).
func (s *UserService) Approve(ctx context.Context, id int64, actor Actor) error {
	return s.review(ctx, id, actor, true, "")
}

// Reject turns an application down; the person may apply again later. The optional reason (at most
// MaxRejectReasonLen characters) goes to the person in the bot and to the audit entry.
func (s *UserService) Reject(ctx context.Context, id int64, reason string, actor Actor) error {
	return s.review(ctx, id, actor, false, reason)
}

// roleService is the role service on the user service's stores, clock and alerts.
func (s *UserService) roleService() *RoleService {
	return &RoleService{R: s.R, Now: s.Now, Alerts: s.Alerts, DefaultLocale: s.DefaultLocale}
}

// isLastActiveAdmin reports whether u is the only active admin.
func (s *UserService) isLastActiveAdmin(ctx context.Context, u User) (bool, error) {
	if !u.IsAdministrator() {
		return false, nil
	}
	n, err := s.R.Users.CountActiveAdmins(ctx)
	return n <= 1, err
}

// requireAdmin refuses an actor who is not an active Administrator: only they turn MCP access on or off. The system
// itself (no user) may.
func (s *UserService) requireAdmin(ctx context.Context, a Actor) error {
	if a.UserID == nil {
		return nil
	}
	u, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	if !u.IsAdministrator() {
		return ErrForbidden
	}
	return nil
}

// guardTarget refuses an actor who would edit, block, move out, unlink or erase a person with rights the actor does
// not have (see coversTarget): a manager can't touch an Administrator or anyone with more rights. The system itself
// (no user) may.
func (s *UserService) guardTarget(ctx context.Context, a Actor, target User) error {
	if a.UserID == nil || len(target.Perms) == 0 {
		return nil
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	return coversTarget(by, target)
}

// mayStripRoles refuses an actor without roles.assign who would close the account of a person holding a role:
// closing it takes every role (spec §8.5), and taking roles is roles.assign's (D2). The system itself (no user) may.
func (s *UserService) mayStripRoles(ctx context.Context, a Actor, target User) error {
	if a.UserID == nil || len(target.Roles) == 0 {
		return nil
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	if !by.Can(PermRolesAssign) {
		return ErrForbidden
	}
	return nil
}

// notOwnResidency refuses an actor who would add, change or remove a residency of their own: a residency makes a
// resident, so only an Administrator gives one to themselves. The system itself (no user) may.
func (s *UserService) notOwnResidency(ctx context.Context, a Actor, userID int64) error {
	if a.UserID == nil || *a.UserID != userID {
		return nil
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	if !by.IsAdministrator() {
		return ErrForbidden
	}
	return nil
}

// Update applies a patch. Phone changes need a user without a linked channel.
func (s *UserService) Update(ctx context.Context, id int64, p UserPatch, actor Actor) (User, error) {
	var out User
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		if p.IsMCP != nil {
			if err := s.requireAdmin(ctx, actor); err != nil {
				return err
			}
		}
		v := validation{}
		if p.FirstName != nil {
			u.FirstName = checkName(v, "firstName", *p.FirstName)
		}
		if p.LastName != nil {
			u.LastName = checkName(v, "lastName", *p.LastName)
		}
		if p.Locale != nil {
			s.checkLocale(v, *p.Locale)
			u.Locale = *p.Locale
		}
		endSessions := false
		if p.Phone != nil {
			phone, err := NormalizePhone(*p.Phone, s.Region)
			if err != nil {
				v.add("phone", "invalid")
			} else if phone != u.Phone {
				chans, err := s.R.Channels.ListByUser(ctx, u.ID)
				if err != nil {
					return err
				}
				if len(chans) > 0 {
					v.add("phone", "linked")
				} else if _, err := s.R.Users.GetByPhone(ctx, phone); err == nil {
					v.add("phone", "taken")
				} else if !errors.Is(err, ErrNotFound) {
					return err
				}
				u.Phone, endSessions = phone, true
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		var actions []string
		if p.IsMCP != nil && *p.IsMCP != u.IsMCP {
			if *p.IsMCP && !u.holds(RoleKeyAdmin) {
				return &ValidationError{Fields: map[string]string{"isMcp": "invalid"}}
			}
			u.IsMCP = *p.IsMCP
			if u.IsMCP {
				actions = append(actions, ActUserMCPGranted)
			} else {
				actions = append(actions, ActUserMCPRevoked)
			}
		}
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if endSessions {
			if err := s.R.Sessions.DeleteByUser(ctx, u.ID); err != nil {
				return err
			}
		}
		if slices.Contains(actions, ActUserMCPRevoked) {
			if err := revokeUserGrants(ctx, s.R, s.Now(), u.ID, actor, ActUserMCPRevoked); err != nil {
				return err
			}
		}
		if p.FirstName != nil || p.LastName != nil || p.Phone != nil || p.Locale != nil {
			actions = append(actions, ActUserUpdated)
		}
		if p.Locale != nil { // the menu speaks the person's language
			if err := queueMenus(ctx, s.R, u.ID); err != nil {
				return err
			}
		}
		for _, a := range actions {
			if err := s.audit(ctx, actor, a, UserTarget(u.ID), nil); err != nil {
				return err
			}
			if a == ActUserMCPGranted {
				if err := s.Alerts.Tell(ctx, AlertMCPGranted, personName(u), actor); err != nil {
					return err
				}
			}
		}
		out = u
		return nil
	})
	return out, err
}

// Disable blocks a user, ends their sessions and takes every role they hold (audited, so nothing comes back on
// Enable); a person with a role is disabled only by a holder of roles.assign.
func (s *UserService) Disable(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		if u.Status == StatusDisabled {
			if u.MovedOutAt == nil {
				return nil
			}
			// Moved out, now blocked as well: they may no longer apply again themselves.
			u.MovedOutAt = nil
			if err := s.R.Users.Update(ctx, &u); err != nil {
				return err
			}
			return s.audit(ctx, actor, ActUserDisabled, UserTarget(id), nil)
		}
		if err := s.mayStripRoles(ctx, actor, u); err != nil {
			return err
		}
		was := u
		if err := s.closeAccount(ctx, &u, actor, ActUserDisabled); err != nil {
			return err
		}
		if err := s.roleService().StripAll(ctx, was, actor, DeactivatedDisabled); err != nil {
			return err
		}
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, ActUserDisabled, UserTarget(id), nil); err != nil {
			return err
		}
		if err := queueMenus(ctx, s.R, id); err != nil { // the menu goes with the account
			return err
		}
		s.deactivated(ctx, was, DeactivatedDisabled)
		return nil
	})
}

// Enable unblocks a user: active again with a linked channel, else awaiting activation, and without roles. Someone
// disabled before roles existed may still hold one: it goes now, so it never comes back by surprise.
func (s *UserService) Enable(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		// An erased or merged account (#497) stays closed for good.
		if u.Status != StatusDisabled || u.ErasedAt != nil || u.MergedInto != nil {
			return ErrConflict
		}
		if err := s.roleService().StripAll(ctx, u, actor, StripLegacyDisabled); err != nil {
			return err
		}
		chans, err := s.R.Channels.ListByUser(ctx, u.ID)
		if err != nil {
			return err
		}
		u.Status, u.MovedOutAt = StatusAwaitingActivation, nil
		if len(chans) > 0 {
			u.Status = StatusActive
		}
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if u.Status == StatusActive {
			if err := s.userActivated(ctx, u.ID); err != nil {
				return err
			}
		}
		return s.audit(ctx, actor, ActUserEnabled, UserTarget(id), nil)
	})
}

// ActivateManually makes an approved person active without a messenger, for
// people who cannot use the bot: they count where active residents count
// (polls, reports), but cannot log in or receive messages until they share
// their phone in the bot, which then links the account.
func (s *UserService) ActivateManually(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if u.Status != StatusAwaitingActivation {
			return ErrConflict
		}
		if len(u.Roles) > 0 { // someone with a role who cannot log in must not count as staff
			return &ValidationError{Fields: map[string]string{"isAdmin": "needs_messenger"}}
		}
		now := s.Now()
		u.Status, u.ActivatedAt = StatusActive, &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserForceActivated, UserTarget(id), nil)
	})
}

// UnlinkChannel removes a messenger link; an active user goes back to awaiting activation.
func (s *UserService) UnlinkChannel(ctx context.Context, userID, channelID int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, userID)
		if err != nil {
			return err
		}
		chans, err := s.R.Channels.ListByUser(ctx, userID)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		idx := slices.IndexFunc(chans, func(c Channel) bool { return c.ID == channelID })
		if idx < 0 {
			return ErrNotFound
		}
		if u.Source == SourceBootstrap {
			return ErrFirstAdmin
		}
		if last, err := s.isLastActiveAdmin(ctx, u); err != nil {
			return err
		} else if last && len(chans) == 1 {
			return ErrLastAdmin
		}
		// Queued while the channel is there: the queue keeps the chat whose menu is deleted.
		if chans[idx].Type == menuMessenger {
			if err := queueMenus(ctx, s.R, userID); err != nil {
				return err
			}
		}
		if err := s.R.Channels.Delete(ctx, channelID); err != nil {
			return err
		}
		if u.Status == StatusActive && len(chans) == 1 {
			u.Status = StatusAwaitingActivation
			if err := s.R.Users.Update(ctx, &u); err != nil {
				return err
			}
			if len(u.Roles) > 0 { // their role labels hang on active holders only
				if err := SyncRoleLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
					return err
				}
			}
		}
		if err := s.R.Sessions.DeleteByUser(ctx, userID); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActChannelUnlinked, UserTarget(userID), map[string]any{"type": chans[idx].Type})
	})
}

func (s *UserService) saveResidency(ctx context.Context, r *Residency, create bool) error {
	v := validation{}
	if err := s.checkResidency(ctx, v, r.PremiseID, r.StatusID, false); err != nil {
		return err
	}
	if err := v.err(); err != nil {
		return err
	}
	var err error
	if create {
		err = s.R.Residencies.Create(ctx, r)
	} else {
		err = s.R.Residencies.Update(ctx, r)
	}
	if errors.Is(err, ErrConflict) {
		return &ValidationError{Fields: map[string]string{"premiseId": "taken"}}
	}
	return err
}

// AddResidency registers a user in another premise. Only an Administrator adds one of their own.
func (s *UserService) AddResidency(ctx context.Context, userID int64, r Residency, actor Actor) (Residency, error) {
	r.UserID, r.CreatedAt = userID, s.Now()
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Users.Get(ctx, userID); err != nil {
			return err
		}
		if err := s.notOwnResidency(ctx, actor, userID); err != nil {
			return err
		}
		if err := s.saveResidency(ctx, &r, true); err != nil {
			return err
		}
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return err
		}
		if err := s.premisesChanged(ctx, userID); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserUpdated, UserTarget(userID), map[string]any{"residencyAdded": r.ID})
	})
	return r, err
}

// UpdateResidency changes a residency's premise or status. Only an Administrator changes one of their own.
func (s *UserService) UpdateResidency(ctx context.Context, r Residency, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Residencies.Get(ctx, r.ID)
		if err != nil {
			return err
		}
		if err := s.notOwnResidency(ctx, actor, old.UserID); err != nil {
			return err
		}
		r.UserID = old.UserID
		if err := s.saveResidency(ctx, &r, false); err != nil {
			return err
		}
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return err
		}
		if err := s.premisesChanged(ctx, r.UserID); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserUpdated, UserTarget(r.UserID), map[string]any{"residencyUpdated": r.ID})
	})
}

// SetApplicationStatus changes the residency status (owner, tenant, ...) an applicant claimed for one premise, while
// their application waits for review: an approval with a correction. It needs only the right to review
// applications; once the person is approved, the status changes through the residency like any other.
func (s *UserService) SetApplicationStatus(ctx context.Context, residencyID, statusID int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		r, err := s.R.Residencies.Get(ctx, residencyID)
		if err != nil {
			return err
		}
		u, err := s.R.Users.Get(ctx, r.UserID)
		if err != nil {
			return err
		}
		if u.Status != StatusPendingApproval {
			return ErrConflict
		}
		if err := s.notOwnResidency(ctx, actor, r.UserID); err != nil {
			return err
		}
		if r.StatusID == statusID {
			return nil
		}
		from := r.StatusID
		r.StatusID = statusID
		if err := s.saveResidency(ctx, &r, false); err != nil {
			return err
		}
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserUpdated, UserTarget(r.UserID),
			map[string]any{"residencyUpdated": r.ID, "statusFrom": from, "statusTo": statusID})
	})
}

// RemoveResidency deletes a residency. Only an Administrator removes one of their own.
func (s *UserService) RemoveResidency(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		r, err := s.R.Residencies.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.notOwnResidency(ctx, actor, r.UserID); err != nil {
			return err
		}
		if err := s.R.Residencies.Delete(ctx, id); err != nil {
			return err
		}
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return err
		}
		if err := s.premisesChanged(ctx, r.UserID); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserUpdated, UserTarget(r.UserID), map[string]any{"residencyRemoved": id})
	})
}

// ResidencyOwner returns the user id a residency belongs to.
func (s *UserService) ResidencyOwner(ctx context.Context, id int64) (int64, error) {
	r, err := s.R.Residencies.Get(ctx, id)
	return r.UserID, err
}

// Card returns a user with channels, residencies, labels and the latest audit entries.
func (s *UserService) Card(ctx context.Context, id int64) (UserCard, error) {
	var c UserCard
	var err error
	if c.User, err = s.R.Users.Get(ctx, id); err != nil {
		return c, err
	}
	if c.Channels, err = s.R.Channels.ListByUser(ctx, id); err != nil {
		return c, err
	}
	if c.Residencies, err = s.R.Residencies.ListByUser(ctx, id); err != nil {
		return c, err
	}
	if c.Residencies, err = WithProxyRights(ctx, s.R, s.Now(), c.Residencies); err != nil {
		return c, err
	}
	if c.LabelIDs, err = s.R.Labels.LabelsOf(ctx, LabelTarget{TargetUser, id}); err != nil {
		return c, err
	}
	if c.LabelIDs == nil {
		c.LabelIDs = []int64{}
	}
	c.Audit, _, err = s.R.Audit.List(ctx, AuditFilter{TargetUserID: &id, Limit: cardAuditSize})
	return c, err
}

// Get returns the user with id.
func (s *UserService) Get(ctx context.Context, id int64) (User, error) {
	return s.R.Users.Get(ctx, id)
}

// List returns users matching f.
func (s *UserService) List(ctx context.Context, f UserFilter) ([]User, int, error) {
	return s.R.Users.List(ctx, f)
}

// CountByStatus returns how many users have status st, leaving out the people whose data was erased.
func (s *UserService) CountByStatus(ctx context.Context, st UserStatus) (int, error) {
	return s.R.Users.CountByStatus(ctx, st)
}

// AuditLog lists audit entries, newest first.
func (s *UserService) AuditLog(ctx context.Context, f AuditFilter) ([]AuditEntry, int, error) {
	return s.R.Audit.List(ctx, f)
}

// AuditTargets names the targets of audit entries for the action log (AuditRepo.Targets).
func (s *UserService) AuditTargets(ctx context.Context, targets []string) (map[string]AuditTarget, error) {
	return s.R.Audit.Targets(ctx, targets)
}

// recordConsent writes the applicant's consent to the membership text they saw (or the current one in
// their language) in the application's transaction; a text replaced meanwhile asks them to look again.
func (s *UserService) recordConsent(ctx context.Context, u User, a Application, actor Actor) error {
	if s.Privacy == nil {
		return nil
	}
	rule, _, err := s.Privacy.Rule(ctx, PurposeAccount)
	if err != nil || !rule.NeedsConsent() {
		return err
	}
	docID := a.ConsentDocumentID
	if docID == 0 {
		d, err := s.Privacy.Text(ctx, DocConsent, PurposeAccount, a.Locale)
		if err != nil {
			return err
		}
		docID = d.ID
	}
	ev := map[string]any{"ip": actor.IP, "locale": a.Locale, "bot": a.Token != ""}
	if a.AgeConfirmed {
		ev["ageConfirmed"] = true
	}
	_, err = s.Privacy.Give(ctx, GiveInput{UserID: &u.ID, Purpose: PurposeAccount, DocumentID: docID, Via: ViaWeb, Evidence: ev}, actor)
	var ve *ValidationError
	if errors.As(err, &ve) && ve.Fields["document"] != "" {
		return &ValidationError{Fields: map[string]string{"consent": "outdated"}}
	}
	return err
}
