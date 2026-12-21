package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The person tools: merging duplicate accounts (#497). As with role_assign, the agent names people only by the phones
// the admin gave it, and never learns who has them: the answer is a proposal whatever the phones, and only the panel's
// preview names the people.

type (
	personMergeIn struct {
		FromPhone string `json:"from_phone" jsonschema:"the duplicate account's phone: this account is closed and everything the person has moves to the other one"`
		IntoPhone string `json:"into_phone" jsonschema:"the phone of the account to keep"`
		Note      string `json:"note,omitempty" jsonschema:"why, for the admin"`
	}
	personMergeOut struct {
		Proposal proposalRef `json:"proposal"`
	}
)

func (t tools) addPersons(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "person_merge", Description: "Ask to merge a person's duplicate account (they registered twice, with two phones) into the account to keep, by the two phones the admin gave you. Everything the person has (premises, ownership records, powers of attorney, roles, labels, cars, requests, field values, ballots in open polls) moves to the kept account, which keeps its own phone and Telegram; the duplicate is closed for good and its phone goes to the audit log. There is no undo. It is always a proposal: an admin sees both people and what moves, and applies or rejects it in the panel; give them the admin_url. The answer is the same whoever has the phones."},
		handler(t, func(ctx context.Context, a domain.Actor, in personMergeIn) (personMergeOut, error) {
			from, err := domain.NormalizePhone(in.FromPhone, d.Users.Region)
			if err != nil {
				return personMergeOut{}, inputError("from_phone must be a phone number, best in international form (+<country code> …)")
			}
			into, err := domain.NormalizePhone(in.IntoPhone, d.Users.Region)
			if err != nil {
				return personMergeOut{}, inputError("into_phone must be a phone number, best in international form (+<country code> …)")
			}
			if from == into {
				return personMergeOut{}, inputError("from_phone and into_phone are the same number")
			}
			target, err := d.Users.MergeTarget(from, into)
			if err != nil {
				return personMergeOut{}, err
			}
			p, err := t.propose(ctx, domain.ProposalPersonMerge, target, domain.PersonMergePayload{FromPhone: from, IntoPhone: into}, in.Note, a)
			if err != nil {
				return personMergeOut{}, err
			}
			return personMergeOut{Proposal: p}, nil
		}))
}
