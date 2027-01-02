package domain

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/plate"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// PetsCode is the pets module: residents' animals and reaching the owner of one that was found.
const PetsCode = "pets"

// PurposePets is keeping a resident's pets so that whoever finds one can reach them.
const PurposePets = "pets.registry"

// FileOwnerPets owns the photos of pets and of found animals in the file store.
const FileOwnerPets = "pets"

// Limits of the pets register.
const (
	MaxPetAbout    = 80
	MaxPetsPerUser = 10
	maxPetTagURL   = 200
	minPetTag      = 4
	maxPetTag      = 24
)

// PetKinds are the kinds of animals; "other" is everything else.
var PetKinds = []string{"dog", "cat", "other"}

// Pet is a resident's animal. About is the one description: "Lara, a red dachshund".
type Pet struct {
	ID        int64
	UserID    int64
	Kind      string
	About     string
	PhotoID   *int64
	Tag       string // the code of another service's tag the pet wears; "": none
	QRCode    string // what our own printed link carries; "": none
	ShowPhone bool   // the code's page shows the owner's phone
	Household bool   // the people the owner lives with see the pet and are called too
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PetInput is what a person writes about a pet.
type PetInput struct {
	Kind      string
	About     string
	PhotoID   int64  // 0: no photo
	Tag       string // as scanned or typed; "": none
	ShowPhone bool
	Household bool
}

// PetQuery filters the admins' list. Q matches the description, the tag, the owner's name or, unless NoContacts, phone.
type PetQuery struct {
	Q          string
	UserID     int64
	NoContacts bool
	Limit      int
	Offset     int
}

// PetRow is a pet with its owner, for admins.
type PetRow struct {
	Pet
	FirstName, LastName string
}

// PetRepo stores the pets.
type PetRepo interface {
	Create(ctx context.Context, p *Pet) error
	Get(ctx context.Context, id int64) (Pet, error)
	// Update saves everything but the code.
	Update(ctx context.Context, p Pet) error
	Delete(ctx context.Context, id int64) error
	ByUser(ctx context.Context, userID int64) ([]Pet, error)
	// Tagged returns every pet with a tag of another service.
	Tagged(ctx context.Context) ([]Pet, error)
	ByKind(ctx context.Context, kind string) ([]Pet, error)
	ByQRCode(ctx context.Context, code string) (Pet, error)
	SetQRCode(ctx context.Context, id int64, code string) error
	// DeleteByUser deletes a person's pets, and what calls remember of them, and returns their photos.
	DeleteByUser(ctx context.Context, userID int64) (photos []int64, err error)
	List(ctx context.Context, q PetQuery) ([]PetRow, int, error)
	// Counts counts the pets by kind, their owners, and those with our code and with another service's tag.
	Counts(ctx context.Context) (PetCounts, error)
	// Block and Blocked take keyed hashes of an outsider's account and phone.
	Block(ctx context.Context, petID int64, who [][]byte, at time.Time) error
	Blocked(ctx context.Context, petID int64, who [][]byte) (bool, error)
}

// PetTarget is the audit target of a pet.
func PetTarget(id int64) string { return "pet:" + strconv.FormatInt(id, 10) }

// Pets audit actions.
const (
	ActPetAdded      = "pets.added"
	ActPetChanged    = "pets.changed"
	ActPetRemoved    = "pets.removed"
	ActPetQRCreated  = "pets.qr_created"
	ActPetQRReplaced = "pets.qr_replaced"
	ActPetQRRemoved  = "pets.qr_removed"
)

// PetService is the pets module.
type PetService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	Files   *FileService
	// Privacy asks for consent to the register where the rules want it; nil asks nothing.
	Privacy       *PrivacyService
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	Messengers    Messengers
	Limits        *ratelimit.Limiter
	PublicURL     string
	Secret        []byte
	// OnDialog is told of an account that started a dialog here, so that others waiting for its text end; nil: none.
	OnDialog func(messenger, externalID string)
	// LoginLink makes a one-time link into the cabinet, for the tag scanner; nil: the bot offers none.
	LoginLink func(ctx context.Context, userID int64, path string) (string, error)
	dialogs   petDialogs
}

// Def is the pets module's registry entry: off by default.
func (s *PetService) Def() ModuleDef {
	return ModuleDef{Code: PetsCode, NameKey: "modules.pets.name", DescriptionKey: "modules.pets.description",
		Nav: []ModuleNav{{Key: "pets", Path: "/my/pets", LabelKey: "cabinet.nav.pets", Icon: "paw"}},
		Purposes: []Purpose{{Code: PurposePets, Category: privacy.CategoryAccount, TitleKey: "privacy.purpose.pets.title",
			DescriptionKey: "privacy.purpose.pets.about", DataKeys: []string{"privacy.data.petAbout", "privacy.data.petPhoto", "privacy.data.petTag"},
			OnWithdraw: func(ctx context.Context, userID int64, _ string) error {
				photos, err := s.R.Pets.DeleteByUser(ctx, userID)
				if err == nil {
					s.dropPhotos(ctx, photos...)
				}
				return err
			}}}}
}

// EraseUser wipes what the found animals a person reported keep of them: the note and the photo.
func (s *PetService) EraseUser(ctx context.Context, userID int64) error {
	photos, err := s.R.PetCalls.EraseCaller(ctx, userID, s.Now())
	if err == nil {
		s.dropPhotos(ctx, photos...)
	}
	return err
}

// dropPhotos deletes photos once the transaction that let go of them is done: a file's bytes can't be rolled back.
func (s *PetService) dropPhotos(ctx context.Context, ids ...int64) {
	if s.Files == nil || len(ids) == 0 {
		return
	}
	storage.AfterCommitCtx(ctx, func(ctx context.Context) {
		for _, id := range ids {
			_ = s.Files.Delete(ctx, FileOwnerPets, id, AuditEntry{})
		}
	})
}

func (s *PetService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

// petCode is what a scanned or typed code says: a code of ours, or the code of another service's tag.
type petCode struct {
	own string
	tag string
}

// readPetCode reads a code as a camera gives it (a link) or a person types it. ok is false for what is neither.
func (s *PetService) readPetCode(raw string) (petCode, bool) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "/") {
		link := raw
		if !strings.Contains(link, "://") {
			link = "https://" + link
		}
		u, err := url.Parse(link)
		if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") && u.Hostname() != "localhost" || u.Scheme != "http" && u.Scheme != "https" {
			return petCode{}, false
		}
		host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
		path := strings.Trim(u.Path, "/")
		parts := strings.Split(path, "/")
		if own, err := url.Parse(s.PublicURL); err == nil && strings.EqualFold(strings.TrimPrefix(own.Host, "www."), host) {
			if c, ok := strings.CutPrefix(path, strings.Trim(VehicleQRPath, "/")+"/"); ok && ownQRCode(c) {
				return petCode{own: c}, true
			}
			return petCode{}, false // another page of ours
		}
		// Animal ID prints the same short code by the picture, so a person may type it instead.
		if (host == "animal-id.net" || strings.HasSuffix(host, ".animal-id.net")) && len(parts) >= 2 && parts[0] == "s" {
			return typedTag(parts[1])
		}
		tag := host + "/" + path
		if u.RawQuery != "" {
			tag += "?" + u.RawQuery
		}
		if path == "" && u.RawQuery == "" || utf8.RuneCountInString(tag) > maxPetTagURL {
			return petCode{}, false
		}
		return petCode{tag: tag}, true
	}
	if c := strings.ToLower(raw); ownQRCode(c) {
		// It may also be another service's code of the same length: both are looked up.
		t, _ := typedTag(raw)
		return petCode{own: c, tag: t.tag}, true
	}
	return typedTag(raw)
}

func typedTag(raw string) (petCode, bool) {
	n := plate.Normalize(raw)
	if l := utf8.RuneCountInString(n); l < minPetTag || l > maxPetTag {
		return petCode{}, false
	}
	return petCode{tag: n}, true
}

func ownQRCode(c string) bool {
	return len(c) == qrCodeLen && strings.Trim(c, qrAlphabet) == ""
}

var tagLookalikes = strings.NewReplacer("A", "4", "O", "0", "I", "1", "L", "1")

// tagKey is what two readings of one tag have in common: people take A for 4 and O for 0 on a small tag.
func tagKey(tag string) string {
	if strings.Contains(tag, "/") {
		return tag
	}
	return tagLookalikes.Replace(tag)
}

// clean checks a pet's input; the tag comes back as it is kept.
func (s *PetService) clean(in PetInput) (PetInput, error) {
	in.About = strings.Join(strings.Fields(in.About), " ")
	in.Tag = strings.TrimSpace(in.Tag)
	v := validation{}
	if !petKind(in.Kind) {
		v.add("kind", "invalid")
	}
	if in.About == "" {
		v.add("about", "required")
	} else if utf8.RuneCountInString(in.About) > MaxPetAbout {
		v.add("about", "too_long")
	}
	if in.Tag != "" {
		if c, ok := s.readPetCode(in.Tag); !ok || c.tag == "" {
			v.add("tag", "invalid")
		} else {
			in.Tag = c.tag
		}
	}
	return in, v.err()
}

func petKind(k string) bool { return k == "dog" || k == "cat" || k == "other" }

// Mine returns a person's pets, oldest first, then those the people they live with share.
func (s *PetService) Mine(ctx context.Context, userID int64) ([]Pet, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return nil, err
	}
	return s.ours(ctx, userID)
}

// UploadPhoto keeps a photo for a pet or a found animal being written down; nothing shows it until that is saved.
func (s *PetService) UploadPhoto(ctx context.Context, userID int64, f UploadFile) (StoredFile, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return StoredFile{}, err
	}
	return s.Files.Upload(ctx, FileOwnerPets, userID, f, []string{FileKindImage}, FileUsage{})
}

// PhotoURL is a link that opens a photo for the viewer; "" without one.
func (s *PetService) PhotoURL(id *int64, viewer int64) string {
	if id == nil || s.Files == nil {
		return ""
	}
	return s.Files.FileURL(*id, viewer)
}

// takePhoto attaches an upload of the person's own.
func (s *PetService) takePhoto(ctx context.Context, userID, id int64) (*int64, error) {
	f, err := s.Files.Live(ctx, FileOwnerPets, id)
	if errors.Is(err, ErrNotFound) || err == nil && (f.AttachedAt != nil || f.UploadedBy == nil || *f.UploadedBy != userID) {
		return nil, &ValidationError{Fields: map[string]string{"photo": "invalid"}}
	} else if err != nil {
		return nil, err
	}
	return &id, s.Files.Attach(ctx, []int64{id})
}

// Add adds a pet of the person's own. The first one may need consent to the register.
func (s *PetService) Add(ctx context.Context, userID int64, in PetInput, a Actor) (Pet, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return Pet{}, err
	}
	in, err := s.clean(in)
	if err != nil {
		return Pet{}, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return Pet{}, err
	}
	if !petPerson(u) {
		return Pet{}, ErrForbidden
	}
	if s.Privacy != nil {
		if err := s.Privacy.Require(ctx, userID, PurposePets, u.Locale); err != nil {
			return Pet{}, err
		}
	}
	var out Pet
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		mine, err := s.R.Pets.ByUser(ctx, userID)
		if err != nil {
			return err
		}
		if len(mine) >= MaxPetsPerUser {
			return &ValidationError{Fields: map[string]string{"about": "too_many_pets"}}
		}
		now := s.Now()
		out = Pet{UserID: userID, Kind: in.Kind, About: in.About, Tag: in.Tag, ShowPhone: in.ShowPhone,
			Household: in.Household, CreatedAt: now, UpdatedAt: now}
		if in.PhotoID != 0 {
			if out.PhotoID, err = s.takePhoto(ctx, userID, in.PhotoID); err != nil {
				return err
			}
		}
		if err := s.R.Pets.Create(ctx, &out); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPetAdded, PetTarget(out.ID), map[string]any{"user_id": userID, "kind": out.Kind})
	})
	return out, err
}

// Update changes a pet of the person's own or one shared with them; any other is not found. PhotoID is the photo it has
// from now on. Whether the pet is shared and its owner's phone shown stays with the owner.
func (s *PetService) Update(ctx context.Context, userID, id int64, in PetInput, a Actor) (Pet, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return Pet{}, err
	}
	in, err := s.clean(in)
	if err != nil {
		return Pet{}, err
	}
	var out Pet
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.shared(ctx, userID, id)
		if err != nil {
			return err
		}
		old := p.PhotoID
		switch {
		case in.PhotoID == 0:
			p.PhotoID = nil
		case old == nil || *old != in.PhotoID:
			if p.PhotoID, err = s.takePhoto(ctx, userID, in.PhotoID); err != nil {
				return err
			}
		}
		p.Kind, p.About, p.Tag, p.UpdatedAt = in.Kind, in.About, in.Tag, s.Now()
		if p.UserID == userID {
			p.ShowPhone, p.Household = in.ShowPhone, in.Household
		}
		if err := s.R.Pets.Update(ctx, p); err != nil {
			return err
		}
		if old != nil && (p.PhotoID == nil || *p.PhotoID != *old) {
			s.dropPhotos(ctx, *old)
		}
		out = p
		return s.audit(ctx, a, ActPetChanged, PetTarget(id), map[string]any{"user_id": userID, "show_phone": p.ShowPhone, "household": p.Household})
	})
	return out, err
}

// Remove removes a pet of the person's own; another person's pet is not found.
func (s *PetService) Remove(ctx context.Context, userID, id int64, a Actor) error {
	return s.remove(ctx, &userID, id, a)
}

// AdminRemove removes anyone's pet.
func (s *PetService) AdminRemove(ctx context.Context, id int64, a Actor) error {
	return s.remove(ctx, nil, id, a)
}

func (s *PetService) remove(ctx context.Context, owner *int64, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Pets.Get(ctx, id)
		if err != nil {
			return err
		}
		if owner != nil && p.UserID != *owner {
			return ErrNotFound
		}
		if err := s.R.Pets.Delete(ctx, id); err != nil {
			return err
		}
		if p.PhotoID != nil {
			s.dropPhotos(ctx, *p.PhotoID)
		}
		return s.audit(ctx, a, ActPetRemoved, PetTarget(id), map[string]any{"user_id": p.UserID, "kind": p.Kind})
	})
}

// List returns a page of everyone's pets with their owners, for admins.
func (s *PetService) List(ctx context.Context, q PetQuery) ([]PetRow, int, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return nil, 0, err
	}
	q.Q = strings.TrimSpace(q.Q)
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	q.Offset = max(q.Offset, 0)
	return s.R.Pets.List(ctx, q)
}

// QRLink is what a pet's own code carries; "" when it has none.
func (s *PetService) QRLink(p Pet) string {
	if p.QRCode == "" {
		return ""
	}
	return strings.TrimRight(s.PublicURL, "/") + VehicleQRPath + p.QRCode
}

// QROn says whether residents may make codes and whoever scans one may call by it.
func (s *PetService) QROn(ctx context.Context) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, PetsCode); err != nil || !on {
		return false, err
	}
	set, err := s.Settings(ctx)
	return set.QRCalls, err
}

// CreateQR gives a pet of the person's own, or one shared with them, a code. One that has a code keeps it, unless replace: then the printed one
// stops working.
func (s *PetService) CreateQR(ctx context.Context, userID, id int64, replace bool, a Actor) (Pet, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return Pet{}, err
	}
	if on, err := s.QROn(ctx); err != nil {
		return Pet{}, err
	} else if !on {
		return Pet{}, ErrForbidden
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return Pet{}, err
	}
	if !petPerson(u) {
		return Pet{}, ErrForbidden
	}
	code, err := newQRCode()
	if err != nil {
		return Pet{}, err
	}
	return s.setQR(ctx, userID, id, code, replace, a)
}

// RemoveQR takes the code of such a pet away: the printed one stops working.
func (s *PetService) RemoveQR(ctx context.Context, userID, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return err
	}
	_, err := s.setQR(ctx, userID, id, "", true, a)
	return err
}

func (s *PetService) setQR(ctx context.Context, userID, id int64, code string, replace bool, a Actor) (Pet, error) {
	var p Pet
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.shared(ctx, userID, id); err != nil {
			return err
		}
		if p.QRCode == code || p.QRCode != "" && !replace {
			return nil
		}
		action := ActPetQRCreated
		if code == "" {
			action = ActPetQRRemoved
		} else if p.QRCode != "" {
			action = ActPetQRReplaced
		}
		if err := s.R.Pets.SetQRCode(ctx, id, code); err != nil {
			return err
		}
		p.QRCode = code
		return s.audit(ctx, a, action, PetTarget(id), map[string]any{"user_id": userID})
	})
	return p, err
}

// petPerson says whether someone may keep pets here and call about one: a resident, or an active holder of pets.manage.
func petPerson(u User) bool { return u.Resident() || u.Can(PermPetsManage) }

// byCode is the pet a code of ours belongs to, and its owner, while the code may be used. ErrNotFound otherwise.
func (s *PetService) byCode(ctx context.Context, code string) (Pet, User, error) {
	if on, err := s.QROn(ctx); err != nil {
		return Pet{}, User{}, err
	} else if !on {
		return Pet{}, User{}, ErrNotFound
	}
	p, err := s.R.Pets.ByQRCode(ctx, code)
	if err != nil {
		return Pet{}, User{}, err
	}
	owner, err := s.R.Users.Get(ctx, p.UserID)
	if err != nil {
		return Pet{}, User{}, err
	}
	if !petPerson(owner) {
		return Pet{}, User{}, ErrNotFound
	}
	return p, owner, nil
}

// QRBotLink is the bot's link for a code that works, and the owner's phone when they chose to show it there.
func (s *PetService) QRBotLink(ctx context.Context, botURL, code string) (link, phone string, err error) {
	p, owner, err := s.byCode(ctx, code)
	if err != nil {
		return "", "", err
	}
	if p.ShowPhone {
		phone = owner.Phone
	}
	return strings.TrimRight(botURL, "/") + "?start=" + PetQRStartPrefix + code, phone, nil
}
