package domain

import (
	"context"
	"io"
	"slices"
)

// The surveyor's signature under the sheets people signed in the cabinet (#109): every sheet carries the signature of
// whoever ran the survey, so they sign them all in one go with a key file in the browser. Paper sheets they sign by hand.

// MeetingCountersign is a sheet signed in the cabinet and the surveyor's signature under it.
type MeetingCountersign struct {
	BallotID   int64
	DocumentID int64
	// Status is a Sig… status, "" when nobody signed it yet; Reason says why a signature was rejected.
	Status string
	Reason string
}

func (c MeetingCountersign) left() bool { return c.Status == "" || c.Status == SigRejected }

// CountersignState is how far the surveyor's signatures are.
type CountersignState struct {
	Sheets  int
	Signed  int
	Waiting int // checked later, or waiting for an admin to confirm the certificate
	// ConfirmDoc is the sheet whose certificate waits for an admin, 0 for none: until then nobody signs on.
	ConfirmDoc int64
	Left    []MeetingCountersign
	// Surveyor is who the sheets name; CertName the caller's own confirmed certificate ("" for none).
	Surveyor string
	CertName string
}

// countersigns loads a voting whose sheets may be countersigned: running or closed.
func (s *MeetingService) countersigns(ctx context.Context, id int64) (Meeting, []MeetingCountersign, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return Meeting{}, nil, err
	}
	if on, err := s.signingOn(ctx); err != nil {
		return Meeting{}, nil, err
	} else if !on {
		return Meeting{}, nil, ErrModuleOff
	}
	m, err := s.R.Meetings.Get(ctx, id)
	if err != nil {
		return m, nil, err
	}
	if m.State != MeetingOpen && m.State != MeetingClosed {
		return m, nil, ErrConflict
	}
	cs, err := s.R.Meetings.Countersigns(ctx, id)
	return m, cs, err
}

// Countersigns says which sheets wait for the surveyor's signature.
func (s *MeetingService) Countersigns(ctx context.Context, u User, id int64) (CountersignState, error) {
	m, cs, err := s.countersigns(ctx, id)
	if err != nil {
		return CountersignState{}, err
	}
	out := CountersignState{Sheets: len(cs), Surveyor: m.Surveyor, Left: []MeetingCountersign{}}
	for _, c := range cs {
		switch {
		case c.left():
			out.Left = append(out.Left, c)
		case c.Status == SigValid:
			out.Signed++
		default:
			out.Waiting++
			if c.Status == SigConfirm {
				out.ConfirmDoc = c.DocumentID
			}
		}
	}
	who, err := s.Signatures.Identity(ctx, u.ID)
	if err != nil {
		return out, err
	}
	if who != nil {
		out.CertName = who.CertName
	}
	return out, nil
}

// CountersignPDF opens the sheet a signature must cover.
func (s *MeetingService) CountersignPDF(ctx context.Context, id, ballot int64) (SignFile, io.ReadCloser, error) {
	c, err := s.countersign(ctx, id, ballot)
	if err != nil {
		return SignFile{}, nil, err
	}
	v, err := s.Signatures.View(ctx, c.DocumentID)
	if err != nil {
		return SignFile{}, nil, err
	}
	return s.Signatures.OpenFile(ctx, c.DocumentID, v.File.ID)
}

func (s *MeetingService) countersign(ctx context.Context, id, ballot int64) (MeetingCountersign, error) {
	_, cs, err := s.countersigns(ctx, id)
	if err != nil {
		return MeetingCountersign{}, err
	}
	i := slices.IndexFunc(cs, func(c MeetingCountersign) bool { return c.BallotID == ballot })
	if i < 0 {
		return MeetingCountersign{}, ErrNotFound
	}
	// The first certificate of a person is confirmed by an admin once; signing on would only pile up the same question.
	if slices.ContainsFunc(cs, func(c MeetingCountersign) bool { return c.Status == SigConfirm }) {
		return MeetingCountersign{}, &ValidationError{Fields: map[string]string{"file": "wait_confirm"}}
	}
	return cs[i], nil
}

// Countersign takes the surveyor's signature under one sheet.
func (s *MeetingService) Countersign(ctx context.Context, u User, id, ballot int64, in UploadFile, a Actor) (SignSignature, error) {
	c, err := s.countersign(ctx, id, ballot)
	if err != nil {
		return SignSignature{}, err
	}
	g, err := s.Signatures.Countersign(ctx, u, c.DocumentID, in)
	if err != nil {
		return g, err
	}
	return g, s.audit(ctx, a, ActMeetingCountersign, id, map[string]any{"ballot": ballot, "document": c.DocumentID, "status": g.Status})
}
