package sqlite_test

import (
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// Every column that names a user is either moved by MergeRecords (#497) or stays with the duplicate on purpose (who
// did what is a recorded fact; sessions, tokens and the like go when the account closes). A new column fails here
// until someone decides which: add it to the right list, and to MergeRecords when it moves.
func TestMergeCoversUserColumns(t *testing.T) {
	moved := []string{
		"residencies.user_id", "user_roles.user_id", "property_owners.user_id", "powers_of_attorney.rep_user_id",
		"vehicles.user_id", "pets.user_id", "requests.author_user_id", "requests.on_behalf_user_id", "request_followers.user_id",
		"request_assignees.user_id", "project_team.user_id", "sign_identities.user_id", "person_notes.user_id",
		"door_rings.user_id", "door_blocks.user_id", "channels.user_id", "guest_passes.issued_by", "guest_passes.accepted_user_id",
		// Moved in open polls and questionnaires through their units (u<id>); the actor columns stay.
		"poll_ballots.cast_by", "questionnaire_responses.by_user",
	}
	stays := []string{
		// Closing the account ends them, or they belong to the messenger account or a moment.
		"sessions.user_id", "login_codes.user_id", "login_links.user_id", "mcp_grants.user_id", "service_accounts.user_id",
		"bot_menu_queue.user_id", "outbox.user_id", "pinned_messages.user_id", "poll_messages.user_id",
		"project_bot_dialogs.user_id", "project_contribution_messages.user_id", "module_page_keys.user_id",
		"module_member_tags.user_id", "vehicle_call_messages.user_id", "vehicle_call_targets.user_id",
		"pet_call_messages.user_id", "pet_call_targets.user_id", "pet_calls.caller_id",
		"door_call_messages.user_id", "door_call_targets.user_id", "door_calls.caller_id",
		"vehicle_calls.caller_id", "consent_events.user_id", "sign_signers.user_id", "meeting_esheets.user_id", "invitations.accepted_user_id",
		"proposals.user_id", "request_entries.author_user_id",
		// Who did what.
		"users.approved_by", "chats.accepted_by", "chats.added_by_user_id", "consent_events.by_user",
		"custom_field_values.updated_by", "custom_fields.created_by", "data_items.created_by", "data_items.updated_by",
		"feed_posts.created_by", "feed_posts.updated_by", "installed_modules.installed_by", "invitations.created_by",
		"language_packs.updated_by", "module_drafts.updated_by", "module_removals.removed_by", "module_versions.installed_by",
		"modules.updated_by", "owner_tax_ids.updated_by", "ownerships.created_by", "ownerships.verified_by",
		"page_versions.created_by", "page_versions.published_by", "penalties.issued_by", "penalty_appeals.decided_by",
		"penalty_chats.lifted_by", "person_notes.updated_by", "poll_changes.by_user", "polls.created_by", "polls.updated_by",
		"powers_of_attorney.created_by", "powers_of_attorney.verified_by", "premises.created_by", "premises.updated_by",
		"privacy_documents.created_by", "privacy_rulesets.created_by", "privacy_rulesets.published_by",
		"meetings.cancelled_by", "meetings.closed_by", "meeting_ballots.created_by", "meeting_ballots.annulled_by", "meetings.created_by", "meetings.started_by",
		"project_contribution_history.by_user", "project_contributions.confirmed_by", "project_contributions.created_by",
		"project_contributions.updated_by", "project_estimate_history.by_user", "project_expense_history.by_user", "project_expenses.created_by",
		"project_expenses.deleted_by", "project_expenses.updated_by", "project_files.deleted_by", "project_files.uploaded_by",
		"project_stages.closed_by", "project_status_posts.posted_by", "project_team.added_by", "projects.created_by",
		"projects.updated_by", "property_documents.deleted_by", "property_documents.uploaded_by", "property_owners.created_by",
		"proposals.decided_by", "questionnaire_files.uploaded_by", "questionnaires.created_by", "questionnaires.updated_by",
		"register_exports.created_by", "request_files.uploaded_by", "files.uploaded_by", "request_process_versions.published_by",
		"request_processes.updated_by", "resident_list.created_by", "service_accounts.created_by", "sign_documents.cancelled_by",
		"sign_documents.created_by", "sign_files.uploaded_by", "sign_identities.confirmed_by", "sign_signatures.reviewed_by",
		"sign_signatures.uploaded_by", "simple_page_versions.created_by", "simple_page_versions.published_by",
		"simple_page_versions.updated_by", "simple_pages.created_by", "vehicle_calls.answered_by", "pet_calls.answered_by", "door_calls.answered_by",
		// A merged account points at the primary.
		"users.merged_into",
	}
	db := sqlitetest.New(t)
	rows, err := db.Q(ctx).QueryContext(ctx, `SELECT m.name || '.' || f."from" FROM sqlite_master m,
		pragma_foreign_key_list(m.name) f WHERE m.type = 'table' AND f."table" = 'users'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(moved, col) && !slices.Contains(stays, col) {
			t.Errorf("%s names a user: decide whether a merge moves it (users.MergeRecords)", col)
		}
	}
}
