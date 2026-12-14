package domain

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nyaruka/phonenumbers"
)

// The resident list (admin panel, People → Resident list) holds the phone numbers of people an admin already knows
// live in the community, with their premise and status when known. An application whose phone Telegram proved and
// whose premises the list covers is approved at once. The people on the list have not agreed to anything yet, so a
// number is kept only as an HMAC with the server secret and a masked form to show (+380 50 ••• ••67): the panel,
// MCP and modules never see it whole, and nothing can read the list back as numbers.

// ResidentListRow is one line of the list.
type ResidentListRow struct {
	ID int64
	// PhoneHash is the hex HMAC of the number in E.164 (see UserService.residentListHash).
	PhoneHash   string
	PhoneMasked string
	// PremiseID and StatusID are what the person may apply for; nil accepts any.
	PremiseID *int64
	StatusID  *int64
	Note      string
	CreatedBy *int64
	CreatedAt time.Time
}

// ApplicationSettings are the community's settings for applications.
type ApplicationSettings struct {
	// PendingCap is how many applications may wait for approval before the form closes for a while; 0 = the
	// built-in default.
	PendingCap int
	// JoinFormHours is how long someone who asked to join a group and got the registration form has to send it
	// before the bot declines their request (#391); nil = DefaultJoinFormHours, 0 = never.
	JoinFormHours *int
	// RejectedEraseDays is how long a rejected applicant's data is kept before the system erases it, unless they
	// apply again (#407); nil = DefaultRejectedEraseDays, 0 = never.
	RejectedEraseDays *int
}

// How long a rejected applicant's data is kept.
const (
	DefaultRejectedEraseDays = 30
	MaxRejectedEraseDays     = 365
)

// RejectedKeep is how long a rejected applicant's data is kept; 0: for good.
func (s ApplicationSettings) RejectedKeep() time.Duration {
	d := DefaultRejectedEraseDays
	if s.RejectedEraseDays != nil {
		d = *s.RejectedEraseDays
	}
	return time.Duration(d) * 24 * time.Hour
}

// The time to send the registration form shown inside a join request.
const (
	DefaultJoinFormHours = 1
	MaxJoinFormHours     = 72
)

// JoinFormDeadline is how long the form may stay unsent; 0: never declined.
func (s ApplicationSettings) JoinFormDeadline() time.Duration {
	h := DefaultJoinFormHours
	if s.JoinFormHours != nil {
		h = *s.JoinFormHours
	}
	return time.Duration(h) * time.Hour
}

// ResidentListRepo stores the resident list and the application settings.
type ResidentListRepo interface {
	// Add stores the rows and sets their ids.
	Add(ctx context.Context, rows []ResidentListRow) error
	ByPhone(ctx context.Context, hash string) ([]ResidentListRow, error)
	// All returns every row, oldest first.
	All(ctx context.Context) ([]ResidentListRow, error)
	// Delete removes the rows with these ids (nil: all of them) and returns how many it removed.
	Delete(ctx context.Context, ids []int64) (int, error)
	Settings(ctx context.Context) (ApplicationSettings, error)
	SaveSettings(ctx context.Context, s ApplicationSettings) error
}

// Audit actions of the resident list and the application settings.
const (
	ActResidentListAdded    = "resident_list.added"
	ActResidentListDeleted  = "resident_list.deleted"
	ActApplicationsSettings = "applications.settings"
)

// AutoApprovedByList is the "auto" detail of a user.approved entry made because of the resident list.
const AutoApprovedByList = "resident_list"

const maxListNote = 200

// The bounds of the pending applications setting.
const (
	// MinPendingCap is the smallest cap an admin may set.
	MinPendingCap = 10
	// MaxPendingCap is the largest cap an admin may set.
	MaxPendingCap = 100000
)

// The states of a list row, by the account its phone belongs to.
const (
	ListWaiting    = "waiting"    // nobody with the number yet
	ListReview     = "review"     // an application waits for an admin
	ListRegistered = "registered" // approved: active or awaiting activation
	ListRejected   = "rejected"
	ListDisabled   = "disabled"
)

// The list hints of a pending application (UserService.ListHints).
const (
	// HintListAuto: the list covers the application; it is approved once the person shares the phone in the bot.
	HintListAuto = "auto"
	// HintListDiffers: the phone is on the list, but not with these premises or statuses.
	HintListDiffers = "differs"
)

func (s *UserService) residentListHash(phone string) string {
	return hex.EncodeToString(HashSecret(s.Secret, "resident-list:"+phone))
}

// MaskPhone shows a number in E.164 in its international form with all but the country code, the next two digits
// and the last two hidden: "+380 50 ••• ••67".
func MaskPhone(e164 string) string {
	text, cc := e164, 0
	if n, err := phonenumbers.Parse(e164, ""); err == nil {
		text, cc = phonenumbers.Format(n, phonenumbers.INTERNATIONAL), len(strconv.Itoa(int(n.GetCountryCode())))
	}
	digits := 0
	for _, r := range text {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	keepHead := cc + 2
	if digits-keepHead < 5 { // too short to show the start: keep only the end
		keepHead = cc
	}
	var b strings.Builder
	i := 0
	for _, r := range text {
		if r < '0' || r > '9' {
			b.WriteRune(r)
			continue
		}
		if i < keepHead || i >= digits-2 {
			b.WriteRune(r)
		} else {
			b.WriteRune('•')
		}
		i++
	}
	return b.String()
}

// listCovers says whether the rows of one phone cover every premise and status of the residencies.
func listCovers(rows []ResidentListRow, rs []Residency) bool {
	if len(rows) == 0 || len(rs) == 0 {
		return false
	}
	for _, r := range rs {
		ok := slices.ContainsFunc(rows, func(l ResidentListRow) bool {
			return (l.PremiseID == nil || *l.PremiseID == r.PremiseID) && (l.StatusID == nil || *l.StatusID == r.StatusID)
		})
		if !ok {
			return false
		}
	}
	return true
}

func rowIDs(rows []ResidentListRow) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// autoApprove approves the pending application of u, inside the caller's transaction, when Telegram has proved its
// phone and the resident list covers its premises. With notify the person hears it in the bot.
func (s *UserService) autoApprove(ctx context.Context, u User, actor Actor, notify bool) (bool, error) {
	if u.Status != StatusPendingApproval || s.R.ResidentList == nil {
		return false, nil
	}
	linked, err := s.hasAnyChannel(ctx, u.ID)
	if err != nil || !linked {
		return false, err
	}
	rows, err := s.R.ResidentList.ByPhone(ctx, s.residentListHash(u.Phone))
	if err != nil || len(rows) == 0 {
		return false, err
	}
	rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
	if err != nil || !listCovers(rows, rs) {
		return false, err
	}
	_, err = s.decide(ctx, u, actor, true, map[string]any{"auto": AutoApprovedByList, "rows": rowIDs(rows)}, notify)
	return err == nil, err
}

// AutoApproveLinked approves the pending application of u when the resident list covers it, right after the person
// proved the phone in the bot (inside that transaction); the bot tells them itself.
func (s *UserService) AutoApproveLinked(ctx context.Context, u User) (User, bool, error) {
	ok, err := s.autoApprove(ctx, u, Actor{}, false)
	if err != nil || !ok {
		return u, false, err
	}
	u, err = s.R.Users.Get(ctx, u.ID)
	return u, err == nil, err
}

// onResidentList says whether a phone (E.164) is on the list.
func (s *UserService) onResidentList(ctx context.Context, phone string) (bool, error) {
	if s.R.ResidentList == nil || phone == "" {
		return false, nil
	}
	rows, err := s.R.ResidentList.ByPhone(ctx, s.residentListHash(phone))
	return len(rows) > 0, err
}

// ListHints returns, for the pending applications among users, what the resident list says of them (HintListAuto or
// HintListDiffers); applications the list does not know are left out.
func (s *UserService) ListHints(ctx context.Context, users []User) (map[int64]string, error) {
	out := map[int64]string{}
	if s.R.ResidentList == nil {
		return out, nil
	}
	for _, u := range users {
		if u.Status != StatusPendingApproval {
			continue
		}
		rows, err := s.R.ResidentList.ByPhone(ctx, s.residentListHash(u.Phone))
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if listCovers(rows, rs) {
			out[u.ID] = HintListAuto
		} else {
			out[u.ID] = HintListDiffers
		}
	}
	return out, nil
}

// ApplicationSettings returns the application settings with the cap in force filled in.
func (s *UserService) ApplicationSettings(ctx context.Context) (ApplicationSettings, error) {
	out := ApplicationSettings{}
	if s.R.ResidentList != nil {
		var err error
		if out, err = s.R.ResidentList.Settings(ctx); err != nil {
			return out, err
		}
	}
	if out.PendingCap <= 0 {
		out.PendingCap = s.PendingCap
	}
	return out, nil
}

// SaveApplicationSettings changes the application settings.
func (s *UserService) SaveApplicationSettings(ctx context.Context, in ApplicationSettings, a Actor) (ApplicationSettings, error) {
	if in.PendingCap < MinPendingCap || in.PendingCap > MaxPendingCap {
		return ApplicationSettings{}, &ValidationError{Fields: map[string]string{"pendingCap": "out_of_range"}}
	}
	cur, err := s.R.ResidentList.Settings(ctx)
	if err != nil {
		return ApplicationSettings{}, err
	}
	if in.JoinFormHours == nil { // not given: kept as it is
		in.JoinFormHours = cur.JoinFormHours
	} else if *in.JoinFormHours < 0 || *in.JoinFormHours > MaxJoinFormHours {
		return ApplicationSettings{}, &ValidationError{Fields: map[string]string{"joinFormHours": "out_of_range"}}
	}
	if in.RejectedEraseDays == nil {
		in.RejectedEraseDays = cur.RejectedEraseDays
	} else if *in.RejectedEraseDays < 0 || *in.RejectedEraseDays > MaxRejectedEraseDays {
		return ApplicationSettings{}, &ValidationError{Fields: map[string]string{"rejectedEraseDays": "out_of_range"}}
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.ResidentList.SaveSettings(ctx, in); err != nil {
			return err
		}
		return s.audit(ctx, a, ActApplicationsSettings, "applications", a.AuditDetails(map[string]any{"pendingCap": in.PendingCap,
			"joinFormHours": in.JoinFormHours, "rejectedEraseDays": in.RejectedEraseDays}))
	})
	return in, err
}

// pendingCap is the cap in force.
func (s *UserService) pendingCap(ctx context.Context) (int, error) {
	st, err := s.ApplicationSettings(ctx)
	return st.PendingCap, err
}

// ApproveMany approves the pending applications with these ids, each on its own; ids that cannot be approved (no
// longer pending, not found, the actor's own) are returned in failed.
func (s *UserService) ApproveMany(ctx context.Context, ids []int64, a Actor) (approved int, failed []int64, err error) {
	if len(ids) == 0 || len(ids) > maxBulk {
		return 0, nil, &ValidationError{Fields: map[string]string{"ids": "invalid"}}
	}
	failed = []int64{}
	for _, id := range ids {
		switch err := s.Approve(ctx, id, a); {
		case err == nil:
			approved++
		case errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden):
			failed = append(failed, id)
		default:
			return approved, failed, err
		}
	}
	return approved, failed, nil
}

const maxBulk = 500

// ---- Import ----

// The import's outcomes per line.
const (
	ListLineAdd       = "add"
	ListLineDuplicate = "duplicate" // the same phone and premise twice in the file
	ListLineExists    = "exists"    // already on the list
	ListLineError     = "error"
)

// ResidentListLine is a line of an import file that is not simply added.
type ResidentListLine struct {
	Line        int
	PhoneMasked string
	Premise     string // as typed
	Outcome     string
	// Errors: phone → invalid; premise → unknown | ambiguous; status → unknown; note → too_long.
	Errors map[string]string
}

// ResidentListImport is what an import adds (or would add, in a dry run).
type ResidentListImport struct {
	Added, Duplicates, Existing, Errors int
	// Approved are the pending applications the new rows approve (would approve).
	Approved int
	// Lines are the lines not added, in file order.
	Lines []ResidentListLine
}

// The columns of a list file.
const (
	listColPhone   = "phone"
	listColPremise = "premise"
	listColHouse   = "house"
	listColStatus  = "status"
	listColNote    = "note"
)

var listHeaders = map[string]string{
	"phone": listColPhone, "phone number": listColPhone, "tel": listColPhone, "telephone": listColPhone, "mobile": listColPhone,
	"телефон": listColPhone, "номер телефону": listColPhone, "тел": listColPhone, "тел.": listColPhone, "мобільний": listColPhone,
	"premise": listColPremise, "apartment": listColPremise, "apt": listColPremise, "flat": listColPremise, "unit": listColPremise,
	"квартира": listColPremise, "кв": listColPremise, "кв.": listColPremise, "приміщення": listColPremise, "№ кв.": listColPremise,
	"номер квартири": listColPremise, "house": listColHouse, "building": listColHouse, "будинок": listColHouse,
	"status": listColStatus, "i am": listColStatus, "статус": listColStatus, "хто": listColStatus, "я": listColStatus,
	"note": listColNote, "notes": listColNote, "comment": listColNote, "примітка": listColNote, "примітки": listColNote,
	"коментар": listColNote,
}

// listPositional are the columns of a file without a header line.
var listPositional = []string{listColPhone, listColPremise, listColStatus, listColNote}

type listFileRow struct {
	line                                int
	phone, premise, house, status, note string
}

// parseResidentList reads a list file or pasted cells: comma, semicolon or tab separated, with a header line naming
// the columns (English or Ukrainian; only the phone is needed) or, without one, phone, premise, status and note in
// that order.
func (s *UserService) parseResidentList(data []byte) ([]listFileRow, error) {
	r := readCSV(data)
	var recs [][]string
	var lines []int
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fileError("invalid")
		}
		line, _ := r.FieldPos(0)
		recs, lines = append(recs, rec), append(lines, line)
	}
	if len(recs) == 0 {
		return nil, fileError("empty")
	}
	cols := map[string]int{}
	for i, h := range recs[0] {
		if col, ok := listHeaders[normHeader(h)]; ok {
			if _, dup := cols[col]; !dup {
				cols[col] = i
			}
		}
	}
	start := 1
	if _, ok := cols[listColPhone]; !ok {
		if len(recs[0]) == 0 {
			return nil, fileError("no_phone")
		}
		if _, err := NormalizePhone(recs[0][0], s.Region); err != nil {
			return nil, fileError("no_phone")
		}
		cols, start = map[string]int{}, 0
		for i, c := range listPositional {
			cols[c] = i
		}
	}
	var out []listFileRow
	for i := start; i < len(recs); i++ {
		rec := recs[i]
		cell := func(col string) string {
			if j, ok := cols[col]; ok && j < len(rec) {
				return strings.TrimSpace(rec[j])
			}
			return ""
		}
		blank := true
		for _, c := range rec {
			blank = blank && strings.TrimSpace(c) == ""
		}
		if blank {
			continue
		}
		if len(out) == MaxImportRows {
			return nil, fileError("too_many_rows")
		}
		out = append(out, listFileRow{line: lines[i], phone: cell(listColPhone), premise: cell(listColPremise), house: cell(listColHouse),
			status: cell(listColStatus), note: cell(listColNote)})
	}
	if len(out) == 0 {
		return nil, fileError("empty")
	}
	return out, nil
}

var premisePrefix = regexp.MustCompile(`(?i)^(кв\.?|квартира|apt\.?|apartment|flat|№|#)\s*`)

// premiseIndex finds premises by the number people type.
type premiseIndex struct {
	byNumber map[string][]Premise
	houses   map[int64]House
}

func (s *UserService) premiseIndex(ctx context.Context) (*premiseIndex, error) {
	return newPremiseIndex(ctx, s.R)
}

func newPremiseIndex(ctx context.Context, r Repos) (*premiseIndex, error) {
	ix := &premiseIndex{byNumber: map[string][]Premise{}, houses: map[int64]House{}}
	houses, err := r.Houses.List(ctx, false)
	if err != nil {
		return nil, err
	}
	ids := []int64{0}
	for _, h := range houses {
		ix.houses[h.ID] = h
		ids = append(ids, h.ID)
	}
	for _, id := range ids {
		ps, err := r.Premises.ByHouse(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			k := normText(p.Number)
			ix.byNumber[k] = append(ix.byNumber[k], p)
		}
	}
	return ix, nil
}

// find returns the premise numbered so (in the house named so, when given): "unknown" when none, "ambiguous" when
// several remain after preferring apartments.
func (ix *premiseIndex) find(number, house string) (Premise, string) {
	cands := ix.byNumber[normText(number)]
	if len(cands) == 0 {
		cands = ix.byNumber[normText(premisePrefix.ReplaceAllString(strings.TrimSpace(number), ""))]
	}
	if house != "" {
		h := normText(house)
		cands = slices.DeleteFunc(slices.Clone(cands), func(p Premise) bool {
			hh, ok := ix.houses[p.HouseID]
			return !ok || (normText(hh.Name) != h && normText(hh.Address) != h)
		})
	}
	if len(cands) > 1 {
		if apts := slices.DeleteFunc(slices.Clone(cands), func(p Premise) bool { return p.Type != PremiseApartment }); len(apts) > 0 {
			cands = apts
		}
	}
	switch len(cands) {
	case 0:
		return Premise{}, "unknown"
	case 1:
		return cands[0], ""
	}
	return Premise{}, "ambiguous"
}

func findStatus(sts []ResidencyStatus, text string) (int64, bool) {
	t := normText(text)
	for _, st := range sts {
		if normText(st.Code) == t {
			return st.ID, true
		}
		for _, n := range st.Names {
			if normText(n) == t {
				return st.ID, true
			}
		}
	}
	return 0, false
}

// ImportResidentList adds the numbers of a list file (or pasted cells) to the resident list; a dry run only says
// what it would do. Then the pending applications the new rows cover are approved.
func (s *UserService) ImportResidentList(ctx context.Context, data []byte, dryRun bool, a Actor) (ResidentListImport, error) {
	if s.R.ResidentList == nil {
		return ResidentListImport{}, ErrTryLater
	}
	file, err := s.parseResidentList(data)
	if err != nil {
		return ResidentListImport{}, err
	}
	var out ResidentListImport
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		ix, err := s.premiseIndex(ctx)
		if err != nil {
			return err
		}
		sts, err := s.R.Statuses.List(ctx, false)
		if err != nil {
			return err
		}
		existing, err := s.R.ResidentList.All(ctx)
		if err != nil {
			return err
		}
		type key struct {
			hash    string
			premise int64
		}
		seen := map[key]bool{}
		for _, r := range existing {
			seen[key{r.PhoneHash, derefOr(r.PremiseID, 0)}] = true
		}
		inFile := map[key]bool{}
		now := s.Now()
		var add []ResidentListRow
		for _, fr := range file {
			l := ResidentListLine{Line: fr.line, Premise: fr.premise, Errors: map[string]string{}}
			phone, err := NormalizePhone(fr.phone, s.Region)
			if err != nil {
				l.Errors["phone"] = "invalid"
			} else {
				l.PhoneMasked = MaskPhone(phone)
			}
			row := ResidentListRow{PhoneMasked: l.PhoneMasked, Note: fr.note, CreatedBy: a.UserID, CreatedAt: now}
			if fr.premise != "" {
				p, problem := ix.find(fr.premise, fr.house)
				if problem != "" {
					l.Errors["premise"] = problem
				} else {
					row.PremiseID = &p.ID
				}
			}
			if fr.status != "" {
				if id, ok := findStatus(sts, fr.status); ok {
					row.StatusID = &id
				} else {
					l.Errors["status"] = "unknown"
				}
			}
			if utf8.RuneCountInString(fr.note) > maxListNote {
				l.Errors["note"] = "too_long"
			}
			if len(l.Errors) > 0 {
				l.Outcome = ListLineError
				out.Errors++
				out.Lines = append(out.Lines, l)
				continue
			}
			row.PhoneHash = s.residentListHash(phone)
			k := key{row.PhoneHash, derefOr(row.PremiseID, 0)}
			dup := inFile[k]
			inFile[k] = true
			switch {
			case dup:
				l.Outcome = ListLineDuplicate
				out.Duplicates++
				out.Lines = append(out.Lines, l)
			case seen[k]:
				l.Outcome = ListLineExists
				out.Existing++
				out.Lines = append(out.Lines, l)
			default:
				add = append(add, row)
			}
		}
		out.Added = len(add)
		if len(add) > 0 {
			if err := s.R.ResidentList.Add(ctx, add); err != nil {
				return err
			}
			if err := s.audit(ctx, a, ActResidentListAdded, "resident_list", a.AuditDetails(map[string]any{"rows": len(add)})); err != nil {
				return err
			}
		}
		// The pending applications the list now covers.
		st := StatusPendingApproval
		pending, _, err := s.R.Users.List(ctx, UserFilter{Status: &st})
		if err != nil {
			return err
		}
		for _, u := range pending {
			ok, err := s.autoApprove(ctx, u, a, true)
			if err != nil {
				return err
			}
			if ok {
				out.Approved++
			}
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return out, err
}

var errDryRun = errors.New("dry run")

func derefOr[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

// ---- Reading ----

// ResidentListFilter picks rows of the list.
type ResidentListFilter struct {
	// State is one of the List* states ("" = all).
	State string
	// Query is a phone number (found by its hash) or a part of the premise number or the note.
	Query  string
	Limit  int
	Offset int
}

// ResidentListEntry is a row with what the system knows of it now.
type ResidentListEntry struct {
	Row     ResidentListRow
	Premise *Premise
	House   string
	Status  *ResidencyStatus
	State   string
	// User is the account with the number, if any.
	User *User
}

// ResidentListPage is a page of the list with the counts of the whole list by state.
type ResidentListPage struct {
	Entries []ResidentListEntry
	Total   int // rows the filter keeps
	Counts  map[string]int
}

func listState(u *User) string {
	if u == nil {
		return ListWaiting
	}
	switch u.Status {
	case StatusPendingApproval:
		return ListReview
	case StatusRejected:
		return ListRejected
	case StatusDisabled:
		return ListDisabled
	}
	return ListRegistered
}

// listUsers maps the phone hashes of the rows to the users with those numbers.
func (s *UserService) listUsers(ctx context.Context, rows []ResidentListRow) (map[string]*User, error) {
	want := map[string]bool{}
	for _, r := range rows {
		want[r.PhoneHash] = true
	}
	users, _, err := s.R.Users.List(ctx, UserFilter{})
	if err != nil {
		return nil, err
	}
	out := map[string]*User{}
	for i := range users {
		if h := s.residentListHash(users[i].Phone); want[h] {
			out[h] = &users[i]
		}
	}
	return out, nil
}

// ResidentList returns a page of the list, newest rows first.
func (s *UserService) ResidentList(ctx context.Context, f ResidentListFilter) (ResidentListPage, error) {
	page := ResidentListPage{Entries: []ResidentListEntry{}, Counts: map[string]int{ListWaiting: 0, ListReview: 0, ListRegistered: 0, ListRejected: 0, ListDisabled: 0}}
	if s.R.ResidentList == nil {
		return page, nil
	}
	rows, err := s.R.ResidentList.All(ctx)
	if err != nil {
		return page, err
	}
	users, err := s.listUsers(ctx, rows)
	if err != nil {
		return page, err
	}
	premiseIDs := []int64{}
	for _, r := range rows {
		if r.PremiseID != nil {
			premiseIDs = append(premiseIDs, *r.PremiseID)
		}
	}
	premises, err := s.R.Premises.GetMany(ctx, premiseIDs)
	if err != nil {
		return page, err
	}
	houses, err := s.R.Houses.List(ctx, true)
	if err != nil {
		return page, err
	}
	houseNames := map[int64]string{}
	for _, h := range houses {
		houseNames[h.ID] = h.Name
	}
	sts, err := s.R.Statuses.List(ctx, true)
	if err != nil {
		return page, err
	}
	statuses := map[int64]ResidencyStatus{}
	for _, st := range sts {
		statuses[st.ID] = st
	}
	q := strings.TrimSpace(f.Query)
	var qHash string
	if q != "" {
		if phone, err := NormalizePhone(q, s.Region); err == nil {
			qHash = s.residentListHash(phone)
		}
	}
	var kept []ResidentListEntry
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		e := ResidentListEntry{Row: r, User: users[r.PhoneHash]}
		e.State = listState(e.User)
		page.Counts[e.State]++
		if r.PremiseID != nil {
			if p, ok := premises[*r.PremiseID]; ok {
				e.Premise, e.House = &p, houseNames[p.HouseID]
			}
		}
		if r.StatusID != nil {
			if st, ok := statuses[*r.StatusID]; ok {
				e.Status = &st
			}
		}
		if f.State != "" && e.State != f.State {
			continue
		}
		if q != "" {
			match := qHash != "" && r.PhoneHash == qHash
			if !match && qHash == "" {
				lq := normText(q)
				match = strings.Contains(normText(r.Note), lq) || (e.Premise != nil && strings.HasPrefix(normText(e.Premise.Number), lq))
			}
			if !match {
				continue
			}
		}
		kept = append(kept, e)
	}
	page.Total = len(kept)
	from := min(f.Offset, len(kept))
	to := len(kept)
	if f.Limit > 0 {
		to = min(from+f.Limit, len(kept))
	}
	page.Entries = append(page.Entries, kept[from:to]...)
	return page, nil
}

// DeleteResidentList removes rows of the list (ids nil: the whole list). Accounts are not touched.
func (s *UserService) DeleteResidentList(ctx context.Context, ids []int64, all bool, a Actor) (int, error) {
	if s.R.ResidentList == nil {
		return 0, ErrTryLater
	}
	if !all && (len(ids) == 0 || len(ids) > maxBulk) {
		return 0, &ValidationError{Fields: map[string]string{"ids": "invalid"}}
	}
	if all {
		ids = nil
	}
	var n int
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if n, err = s.R.ResidentList.Delete(ctx, ids); err != nil || n == 0 {
			return err
		}
		return s.audit(ctx, a, ActResidentListDeleted, "resident_list", a.AuditDetails(map[string]any{"rows": n, "all": all}))
	})
	return n, err
}
