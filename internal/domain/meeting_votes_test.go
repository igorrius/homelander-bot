package domain

import (
	"testing"
	"time"
)

func share(ownership, owner, premise int64, name string, area int64, num, den int) BallotShare {
	return BallotShare{OwnershipID: ownership, OwnerID: owner, PremiseID: premise, OwnerName: name, Area: area, Share: Share{num, den}}
}

func ballot(id int64, day string, answers map[int64]string, ss ...BallotShare) MeetingBallot {
	return MeetingBallot{ID: id, Way: BallotSheet, SignedOn: day, Answers: answers, Shares: ss}
}

func TestCountByArea(t *testing.T) {
	q := MeetingQuestion{ID: 1, Counting: CountByArea, Majority: 50, OnSheet: true}
	yes, no := map[int64]string{1: AnswerFor}, map[int64]string{1: AnswerAgainst}
	at := time.Now()
	annulled := ballot(4, "", yes, share(4, 4, 4, "D", 5000, 1, 1))
	annulled.AnnulledAt = &at
	invalid := ballot(5, "", yes, share(5, 5, 5, "E", 5000, 1, 1))
	invalid.Invalid = InvalidWords
	bs := []MeetingBallot{ballot(1, "", yes, share(1, 1, 1, "A", 10000, 1, 3)), ballot(2, "", yes, share(2, 2, 1, "B", 10000, 1, 3)),
		ballot(3, "", no, share(3, 3, 1, "C", 10000, 1, 3)), annulled, invalid}
	r := countQuestion(q, 1, bs, 20000, false)
	if r.For != 6667 || r.Against != 3333 || r.Verdict != VerdictWaiting || r.Missing != 3334 {
		t.Errorf("open = %+v", r)
	}
	if r := countQuestion(q, 1, bs, 20000, true); r.Verdict != VerdictRejected {
		t.Errorf("closed = %+v", r)
	}
	// Exactly half is not a majority; one hundredth of a square metre more is.
	half := []MeetingBallot{ballot(1, "", yes, share(1, 1, 1, "A", 10000, 1, 1))}
	if r := countQuestion(q, 1, half, 20000, true); r.Verdict != VerdictRejected || r.Missing != 1 {
		t.Errorf("half = %+v", r)
	}
	if r := countQuestion(q, 1, half, 19999, true); r.Verdict != VerdictAccepted || r.Missing != 0 {
		t.Errorf("over half = %+v", r)
	}
	q.Withdrawn = true
	if r := countQuestion(q, 1, half, 100, true); r.Verdict != VerdictWithdrawn || r.For != 0 {
		t.Errorf("withdrawn = %+v", r)
	}
}

func TestCountByOwner(t *testing.T) {
	q := MeetingQuestion{ID: 1, Counting: CountByOwner, Majority: 50, OnSheet: true}
	yes, no := map[int64]string{1: AnswerFor}, map[int64]string{1: AnswerAgainst}
	// One owner of two flats changed their mind on the second sheet: one vote, the later one.
	bs := []MeetingBallot{ballot(1, "2026-12-02", no, share(1, 7, 1, "A", 100, 1, 1)), ballot(2, "2026-12-01", yes, share(2, 7, 2, "A", 100, 1, 1)),
		ballot(3, "2026-12-01", yes, share(0, 0, 3, "Bob  Brown", 100, 1, 2)), ballot(4, "2026-12-01", yes, share(0, 0, 4, "bob brown", 100, 1, 1))}
	if r := countQuestion(q, 1, bs, 0, true); r.Verdict != VerdictNoOwners || r.For != 1 || r.Against != 1 {
		t.Errorf("owners not known = %+v", r)
	}
	if r := countQuestion(q, 1, bs, 10, false); r.Base != BaseOwners || r.Missing != 5 {
		t.Errorf("of ten owners = %+v", r)
	}
	q.OnSheet = false // the chair is elected by those present
	if r := countQuestion(q, 1, bs[2:3], 0, false); r.Base != BasePresent || r.Total != 1 || r.Verdict != VerdictAccepted {
		t.Errorf("present = %+v", r)
	}
}

func TestMeetingTurnoutCountsAShareOnce(t *testing.T) {
	a := share(1, 1, 1, "A", 6000, 1, 2)
	atMeeting := ballot(1, "", map[int64]string{1: AnswerFor}, a)
	atMeeting.Way = BallotMeeting
	bs := []MeetingBallot{atMeeting, ballot(2, "", map[int64]string{2: AnswerFor}, a), ballot(3, "", map[int64]string{2: AnswerFor}, share(0, 0, 2, "B", 4000, 1, 1))}
	ps := []MeetingPremise{{ID: 1, Area: 6000}, {ID: 2, Area: 4000}, {ID: 3, Area: 1000}}
	r := meetingTurnout(ps, 11000, bs)
	if r.Full != 1 || r.Part != 1 || r.Voted != 7000 || r.Owners != 2 || r.Sheets != 2 || r.AtMeeting != 1 || r.NoScan != 2 {
		t.Errorf("turnout = %+v", r)
	}
}

func TestCutPercent(t *testing.T) {
	for want, x := range map[string][2]int64{"49,99%": {49999, 100000}, "50%": {1, 2}, "33,33%": {1, 3}, "0%": {0, 5}, "100%": {5, 5}, "12,5%": {1, 8}, "—": {1, 0}} {
		if got := cutPercent("uk", x[0], x[1]); got != want {
			t.Errorf("%v = %s, want %s", x, got, want)
		}
	}
}
