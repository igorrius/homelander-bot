package domain

import (
	"context"
	"html"
	"strconv"
	"strings"
)

// The module's private messages: a signer hears they must sign (with the link to the document), and of their
// signature's result when it was not settled at once; the people who hold signatures.manage hear of a first signature
// to confirm and of a document everyone signed, as does whoever made it.

func (s *SignatureService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *SignatureService) userLoc(ctx context.Context, u User) string {
	if s.I18n == nil {
		return "uk"
	}
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

func signOrigin(id int64) string { return "signatures:" + strconv.FormatInt(id, 10) }

func (s *SignatureService) docLink(ctx context.Context, d SignDocument, panel bool) string {
	id := d.ID
	if s.PublicURL == "" {
		return ""
	}
	base := strings.TrimRight(s.PublicURL, "/")
	if panel {
		return base + "/admin/signatures/" + strconv.FormatInt(id, 10)
	}
	if src := s.Sources[d.Source]; src != nil {
		if p := src.Path(ctx, id); p != "" {
			return base + p
		}
	}
	return base + "/my/signatures/" + strconv.FormatInt(id, 10)
}

// signerLink is where a signer sees their signature: the document, or for a surveyor the page of all the sheets.
func (s *SignatureService) signerLink(ctx context.Context, d SignDocument, surveyor bool) string {
	if src := s.Sources[d.Source]; surveyor && src != nil {
		p := src.CountersignPath(ctx, d.ID)
		if s.PublicURL == "" || p == "" {
			return ""
		}
		return strings.TrimRight(s.PublicURL, "/") + p
	}
	return s.docLink(ctx, d, false)
}

func (s *SignatureService) message(ctx context.Context, loc, key string, d SignDocument, panel bool, data map[string]any) OutMessage {
	return s.linked(loc, key, d, s.docLink(ctx, d, panel), data)
}

func (s *SignatureService) linked(loc, key string, d SignDocument, link string, data map[string]any) OutMessage {
	if data == nil {
		data = map[string]any{}
	}
	data["Title"] = html.EscapeString(d.Title)
	var b strings.Builder
	b.WriteString(s.I18n.T(loc, "notify.signatures."+key, data, nil))
	if link != "" {
		b.WriteString("\n\n<a href=\"" + html.EscapeString(link) + "\">" + s.I18n.T(loc, "notify.signatures.open", nil, nil) + "</a>")
	}
	return OutMessage{Text: b.String(), HTML: true}
}

func (s *SignatureService) sendTo(ctx context.Context, userID int64, d SignDocument, build func(loc string) OutMessage) {
	if s.Notifier == nil || s.I18n == nil {
		return
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return
	}
	_, _ = s.Notifier.SendToUser(ctx, u.ID, build(s.userLoc(ctx, u)), signOrigin(d.ID))
}

// tellSigner asks a person to sign a document.
func (s *SignatureService) tellSigner(ctx context.Context, userID int64, d SignDocument) {
	s.sendTo(ctx, userID, d, func(loc string) OutMessage { return s.message(ctx, loc, "asked", d, false, nil) })
}

// tellResult tells the signer how a signature that was not settled at once ended.
func (s *SignatureService) tellResult(ctx context.Context, signer SignSigner, d SignDocument, g SignSignature) {
	surveyor := signer.Role == SignerSurveyor
	if signer.UserID == nil || (d.Source != "" && g.Status == SigValid && !surveyor) { // the source tells what came of it
		return
	}
	key := "valid"
	switch g.Status {
	case SigRejected:
		key = "rejected"
	case SigConfirm:
		key = "checked"
	}
	s.sendTo(ctx, *signer.UserID, d, func(loc string) OutMessage {
		reason := ""
		if g.Reason != "" {
			reason = s.I18n.T(loc, "notify.signatures.reason."+g.Reason, nil, nil)
		}
		return s.linked(loc, key, d, s.signerLink(ctx, d, surveyor), map[string]any{"Reason": html.EscapeString(reason)})
	})
}

// managers are the active people who hold signatures.manage.
func (s *SignatureService) managers(ctx context.Context) []User {
	active := StatusActive
	us, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermSignaturesManage, Status: &active, Limit: 200})
	if err != nil {
		return nil
	}
	return us
}

// tellConfirm asks the managers to confirm a person's first certificate.
func (s *SignatureService) tellConfirm(ctx context.Context, d SignDocument, signer SignSigner) {
	for _, m := range s.managers(ctx) {
		if signer.UserID != nil && m.ID == *signer.UserID {
			continue // nobody confirms their own certificate
		}
		s.sendTo(ctx, m.ID, d, func(loc string) OutMessage {
			return s.message(ctx, loc, "confirm", d, true, map[string]any{"Name": html.EscapeString(signer.Name)})
		})
	}
}

// tellCompleted tells whoever made the document, and every signer, that everyone signed it.
func (s *SignatureService) tellCompleted(ctx context.Context, d SignDocument) {
	if src := s.Sources[d.Source]; src != nil {
		src.Tell(ctx, d.ID)
		return
	}
	told := map[int64]bool{}
	if d.CreatedBy != nil {
		told[*d.CreatedBy] = true
		s.sendTo(ctx, *d.CreatedBy, d, func(loc string) OutMessage { return s.message(ctx, loc, "completed", d, true, nil) })
	}
	signers, err := s.R.Signatures.Signers(ctx, d.ID)
	if err != nil {
		return
	}
	for _, sg := range signers {
		if sg.UserID == nil || told[*sg.UserID] {
			continue
		}
		told[*sg.UserID] = true
		s.sendTo(ctx, *sg.UserID, d, func(loc string) OutMessage { return s.message(ctx, loc, "completed", d, false, nil) })
	}
}
