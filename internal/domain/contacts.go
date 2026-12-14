package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// Personal contacts (spec §5.4) are a person's phone and their messenger account: username and external id. Staff
// see them only with people.contacts; everyone else gets the phone masked (MaskPhone) and no messenger account.
// The masking is done here, on the server, for the panel and the bot's staff messages alike: callers pass the person
// who will read the value as viewer.

// ContactsFor returns the phone and messenger username of a person as viewer may see them: unchanged with
// people.contacts, else the phone masked and no username.
func ContactsFor(viewer User, phone, username string) (string, string) {
	if viewer.Can(PermPeopleContacts) {
		return phone, username
	}
	if phone != "" {
		phone = MaskPhone(phone)
	}
	return phone, ""
}

// ExternalIDFor returns a messenger account id (a person's id in the messenger) as viewer may see it: "" without
// people.contacts.
func ExternalIDFor(viewer User, externalID string) string {
	if viewer.Can(PermPeopleContacts) {
		return externalID
	}
	return ""
}

// wholePhone is a value that is a phone as the system stores or shows one: "+" and digits, maybe spaced or grouped.
var wholePhone = regexp.MustCompile(`^\+[0-9][0-9 ()-]{6,20}[0-9]$`)

// MaskIfPhone masks s for viewer when it is a phone number (a name field that holds a nameless person's phone, an
// audit detail); any other text stays as it is.
func MaskIfPhone(viewer User, s string) string {
	if viewer.Can(PermPeopleContacts) || !wholePhone.MatchString(strings.TrimSpace(s)) {
		return s
	}
	return MaskPhone(strings.TrimSpace(s))
}

// DisplayName is how viewer sees a person: their full name; a nameless person by their phone with people.contacts,
// else (or without a phone) as "#<id>".
func DisplayName(viewer User, u User) string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	if u.Phone != "" && viewer.Can(PermPeopleContacts) {
		return u.Phone
	}
	return "#" + strconv.FormatInt(u.ID, 10)
}

// ForViewer returns the results as viewer may see them: the answers to phone questions are the respondents'
// phones, masked without people.contacts (in the rows and in the summary). r itself is not changed.
func (r QResults) ForViewer(viewer User) QResults {
	if viewer.Can(PermPeopleContacts) {
		return r
	}
	phones := map[string]bool{}
	for _, p := range r.Questionnaire.Schema.Pages {
		for _, q := range p.Questions {
			if q.Type == QPhone {
				phones[q.ID] = true
			}
		}
	}
	if len(phones) == 0 {
		return r
	}
	rows := make([]QResultRow, len(r.Rows))
	for i, row := range r.Rows {
		if row.Response != nil {
			resp := *row.Response
			resp.Answers = make(map[string]QAnswer, len(row.Response.Answers))
			for id, a := range row.Response.Answers {
				if phones[id] && a.Text != "" {
					a.Text = MaskPhone(a.Text)
				}
				resp.Answers[id] = a
			}
			row.Response = &resp
		}
		rows[i] = row
	}
	sum := make([]QQuestionSummary, len(r.Summary))
	for i, s := range r.Summary {
		if phones[s.ID] {
			texts := make([]string, len(s.Texts))
			for j, t := range s.Texts {
				texts[j] = MaskPhone(t)
			}
			s.Texts = texts
		}
		sum[i] = s
	}
	r.Rows, r.Summary = rows, sum
	return r
}

// phoneInText is a phone written in free text: "+" and 9 to 15 digits, maybe grouped by spaces, "-", "(" and ")".
var phoneInText = regexp.MustCompile(`\+[0-9](?:[ ()-]*[0-9]){8,14}`)

// MaskPhonesInText masks every phone written in text (a module's message, a note) for viewer, as MaskPhone does;
// unchanged for a viewer with people.contacts. A nil viewer is a chat or topic: phones are always masked there.
func MaskPhonesInText(viewer *User, text string) string {
	if viewer != nil && viewer.Can(PermPeopleContacts) {
		return text
	}
	return phoneInText.ReplaceAllStringFunc(text, func(m string) string {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m)
		return MaskPhone("+" + digits)
	})
}
