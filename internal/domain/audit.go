package domain

import (
	"context"
	"strconv"
	"time"
)

// AuditEntry records one security-relevant action.
type AuditEntry struct {
	ID          int64
	At          time.Time
	ActorUserID *int64
	// ActorService is the code of a module that acted by itself (its service
	// account); empty for people and the bot.
	ActorService string
	Action       string
	Target       string
	Details      map[string]any
	IP           string
	// TargetName is the name Target had when the entry was written (kept so a deleted object stays named); the
	// repository fills it on Add for objects that are not people. A plain name is under "".
	TargetName LocalizedText
}

// AuditTarget is what the action log knows about an entry's target: its name and, for links, the id of the record
// it lives under (a premise for an ownership, a house for an entrance, a person for a vehicle).
type AuditTarget struct {
	// Names is the name now, or the last one kept when Gone. A plain name is under "".
	Names LocalizedText
	// Ref is the id of the record the target's page is under; 0: the target's own id is enough.
	Ref int64
	// Gone: the object no longer exists (Names, if any, is the name it had).
	Gone bool
}

// AuditFilter narrows an audit listing; TargetUserID selects "user:<id>".
type AuditFilter struct {
	TargetUserID *int64
	Target       string // one exact target, e.g. "penalty:3"
	// Actions keeps entries with one of these actions; empty = any.
	Actions []string
	// ActionPrefixes keeps entries whose action starts with one of these ("data."); empty = any.
	ActionPrefixes []string
	// HideTargetPrefixes drops entries whose target starts with one of these ("user:").
	HideTargetPrefixes []string
	// Via keeps entries made through a channel ("mcp"); Grant those of one agent's grant.
	Via   string
	Grant int64
	// Since and Until keep entries at or after Since and before Until (zero: open).
	Since, Until time.Time
	Limit        int
	Offset       int
}

// AuditRepo stores audit entries; they are never changed or deleted.
type AuditRepo interface {
	Add(ctx context.Context, e AuditEntry) error
	List(ctx context.Context, f AuditFilter) ([]AuditEntry, int, error)
	// Targets names targets for the action log, as they are now; a deleted one by the name it had when last written
	// to the log. Targets of a kind with no name (a data key, "site") are left out.
	Targets(ctx context.Context, targets []string) (map[string]AuditTarget, error)
}

// Audit action names.
const (
	ActUserApplied  = "user.applied"
	ActUserApproved = "user.approved"
	ActUserRejected = "user.rejected"
	ActUserCreated  = "user.created"
	ActUserUpdated  = "user.updated"
	ActUserDisabled = "user.disabled"
	ActUserEnabled  = "user.enabled"
	// ActUserAdminGranted, ActUserAdminRevoked, ActUserOperatorGranted, ActUserOperatorRevoked, ActUserResidentSet
	// and ActUserResidentUnset are no longer written (roles are given with ActRoleAssigned and ActRoleUnassigned, a
	// resident is someone with a residency); they stay so the older entries of the audit log keep their texts.
	ActUserAdminGranted    = "user.admin_granted"
	ActUserAdminRevoked    = "user.admin_revoked"
	ActUserMCPGranted      = "user.mcp_granted"
	ActUserOperatorGranted = "user.operator_granted"
	ActUserOperatorRevoked = "user.operator_revoked"
	ActUserMCPRevoked      = "user.mcp_revoked"
	ActUserResidentSet     = "user.resident_set"
	ActUserResidentUnset   = "user.resident_unset"
	ActChannelLinked       = "channel.linked"
	ActChannelUnlinked     = "channel.unlinked"
	ActAuthCodeSent        = "auth.code_sent"
	ActAuthLogin           = "auth.login"
	ActAuthLoginFailed     = "auth.login_failed"
	ActAuthLogout          = "auth.logout"
	ActHouseCreated        = "house.created"
	ActHouseUpdated        = "house.updated"
	ActStatusCreated       = "status.created"
	ActStatusUpdated       = "status.updated"
	ActSiteUpdated         = "site.updated"
	// The site picture was removed; these two stay for older audit entries.
	ActSitePictureSet     = "site.picture_set"
	ActSitePictureRemoved = "site.picture_removed"
	ActSiteIconSet        = "site.icon_set"
	ActSiteIconReset      = "site.icon_reset"
	ActSiteMenuUpdated    = "site.menu_updated"
	ActAssetDeleted       = "asset.deleted"
	ActBootstrapAdmin     = "bootstrap.admin_created"
	ActChatAdded          = "chat.added"
	ActChatAutoLeft       = "chat.auto_left"
	ActChatAccepted       = "chat.accepted"
	ActChatLeft           = "chat.left"
	ActChatRemoved        = "chat.removed"
	ActChatMoved          = "chat.moved"
	ActChatMuted          = "chat.muted"
	ActChatUnmuted        = "chat.unmuted"
	ActChatJoinFormOn     = "chat.join_form_on"
	ActChatJoinFormOff    = "chat.join_form_off"
	ActTopicRenamed       = "topic.renamed"
	ActLabelCreated       = "label.created"
	ActLabelUpdated       = "label.updated"
	ActLabelDeleted       = "label.deleted"
	ActLabelBound         = "label.bound"
	ActLabelUnbound       = "label.unbound"
	ActNotificationsSaved = "notifications.updated"
	ActUserActivated      = "user.activated"
	ActUserForceActivated = "user.activated_manually"
)

// Audit actions of invitations (roles and access, spec §6). The target is InvitationTarget; the raw code is never
// in the details.
const (
	ActInvitationCreated  = "invitation.created"
	ActInvitationAccepted = "invitation.accepted"
	ActInvitationRevoked  = "invitation.revoked"
	ActInvitationExpired  = "invitation.expired"
)

// InvitationTarget is the audit target of an invitation.
func InvitationTarget(id int64) string { return "invitation:" + strconv.FormatInt(id, 10) }

// UserTarget is the audit target of a user.
func UserTarget(id int64) string { return "user:" + strconv.FormatInt(id, 10) }

// HouseTarget is the audit target of a house.
func HouseTarget(id int64) string { return "house:" + strconv.FormatInt(id, 10) }

// StatusTarget is the audit target of a residency status.
func StatusTarget(id int64) string { return "status:" + strconv.FormatInt(id, 10) }

// SiteTarget is the audit target of site settings.
const SiteTarget = "site"

// Data space audit actions.
const (
	ActDataCreated       = "data.created"
	ActDataUpdated       = "data.updated"
	ActDataDeleted       = "data.deleted"
	ActDataVisibilitySet = "data.visibility_set"
	ActDataRowsChanged   = "data.rows_changed"
	// The public flag became a visibility; this stays for older audit entries.
	ActDataPublicSet = "data.public_set"
)

// DataTarget is the audit target of a data item.
func DataTarget(key string) string { return "data:" + key }

// Page audit actions.
const (
	ActPageDraftCreated = "page.draft_created"
	ActPageDraftUpdated = "page.draft_updated"
	ActPagePublished    = "page.published"
	ActPageUnpublished  = "page.unpublished"
	ActPageDeleted      = "page.deleted"
)

// PageTarget is the audit target of a page version.
func PageTarget(id int64) string { return "page:" + strconv.FormatInt(id, 10) }

// Module audit actions.
const (
	ActModuleEnabled       = "module.enabled"
	ActModuleDisabled      = "module.disabled"
	ActModuleSettingsSaved = "module.settings_saved"
)

// Feed audit actions.
const (
	ActFeedPostCreated   = "feed.post_created"
	ActFeedPostPublished = "feed.post_published"
	ActFeedPostUpdated   = "feed.post_updated"
	ActFeedPostDeleted   = "feed.post_deleted"
	// ActFeedPostUnpinned: an important post was unpinned in Telegram.
	ActFeedPostUnpinned = "feed.post_unpinned"
)

// FeedPostTarget is the audit target of a feed post.
func FeedPostTarget(id int64) string { return "feed_post:" + strconv.FormatInt(id, 10) }

// Polls (module "polls") audit actions.
const (
	ActPollCreated     = "poll.created"
	ActPollUpdated     = "poll.updated"
	ActPollPublished   = "poll.published"
	ActPollExtended    = "poll.extended"
	ActPollClosed      = "poll.closed"
	ActPollCancelled   = "poll.cancelled"
	ActPollDeleted     = "poll.deleted"
	ActPollVoteCast    = "poll.vote_cast"
	ActPollVoteChanged = "poll.vote_changed"
	// ActReportExported is a closed-level report downloaded (details: kind, level, format).
	ActReportExported = "report.exported"
	// ActReportRead is a report's data read by an AI agent through MCP (report_data; details: kind, level, format
	// "json"), at either level.
	ActReportRead = "report.read"
	// ActReportPosted is a report card posted to chats (details: kind, id, chats, pin, replaced).
	ActReportPosted = "report.posted"
	// ActInvitePosted is the invitation to join posted to chats (details: chats, pin, labelIds).
	ActInvitePosted = "invite.posted"
)

// Questionnaires (module "questionnaires") audit actions.
const (
	ActQuestionnaireCreated   = "questionnaire.created"
	ActQuestionnaireUpdated   = "questionnaire.updated"
	ActQuestionnairePublished = "questionnaire.published"
	ActQuestionnaireClosed    = "questionnaire.closed"
	ActQuestionnaireCancelled = "questionnaire.cancelled"
	ActQuestionnaireDeleted   = "questionnaire.deleted"
	// ActQuestionnaireAnswered is a response submitted (details: unit).
	ActQuestionnaireAnswered = "questionnaire.answered"
	// ActQuestionnaireAnswerChanged is a submitted response changed (details: unit).
	ActQuestionnaireAnswerChanged = "questionnaire.answer_changed"
	// ActQuestionnaireExported is responses downloaded (details: format, rows).
	ActQuestionnaireExported = "questionnaire.exported"
	// ActQuestionnaireReminded is a reminder to those who haven't answered (details: people, by).
	ActQuestionnaireReminded = "questionnaire.reminded"
	// ActQuestionnaireFileViewed is a holder of questionnaires.manage opening a file of a unit they don't answer for
	// (details: file, fileName, unit).
	ActQuestionnaireFileViewed = "questionnaire.file_viewed"
)

// PollTarget is the audit target of a poll.
func PollTarget(id int64) string { return "poll:" + strconv.FormatInt(id, 10) }

// Simple pages (module "pages") audit actions.
const (
	ActPagesPageCreated  = "pages.page_created"
	ActPagesPageUpdated  = "pages.page_updated"
	ActPagesPageDeleted  = "pages.page_deleted"
	ActPagesDraftCreated = "pages.draft_created"
	ActPagesDraftUpdated = "pages.draft_updated"
	ActPagesDraftDeleted = "pages.draft_deleted"
	ActPagesPublished    = "pages.published"
	ActPagesUnpublished  = "pages.unpublished"
	ActPagesSent         = "pages.sent"
)

// SimplePageTarget is the audit target of a simple page.
func SimplePageTarget(id int64) string { return "simple_page:" + strconv.FormatInt(id, 10) }
