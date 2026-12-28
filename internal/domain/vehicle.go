package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/plate"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// VehiclesCode is the vehicles module: residents' cars and "call the owner" (epic #341).
const VehiclesCode = "vehicles"

// PurposeVehicles is keeping a resident's cars (plate and name) so that admins and neighbours can reach them.
const PurposeVehicles = "vehicles.registry"

// Limits of the vehicles registry.
const (
	MaxVehicleName     = 40
	MaxVehiclesPerUser = 10
)

// Vehicle is a resident's car. A plate has one form (package plate), stored once and shown everywhere: "ка 1609-тв"
// is KA1609TB. Plate and PlateNorm are the same; both stay for the API and the modules' events.
type Vehicle struct {
	ID        int64
	UserID    int64
	Name      string
	Plate     string
	PlateNorm string
	QRCode    string // what the car's printed link carries; "": no code
	CreatedAt time.Time
	UpdatedAt time.Time
}

// VehicleInput is what a person or an admin writes about a car.
type VehicleInput struct {
	Name  string
	Plate string
}

// VehicleQuery filters the admins' list. Q matches the normalised plate (any part), the owner's name or, unless
// NoContacts (a viewer without people.contacts, spec §5.4), the owner's phone.
type VehicleQuery struct {
	Q          string
	UserID     int64 // 0: everyone
	NoContacts bool
	Limit      int
	Offset     int
}

// VehicleRow is a car with its owner, for admins.
type VehicleRow struct {
	Vehicle
	FirstName, LastName string
}

// VehicleRepo stores the cars.
type VehicleRepo interface {
	// Create fails with ErrConflict when the person already has that plate.
	Create(ctx context.Context, v *Vehicle) error
	Get(ctx context.Context, id int64) (Vehicle, error)
	// Update fails with ErrConflict when the person already has the new plate.
	Update(ctx context.Context, v Vehicle) error
	Delete(ctx context.Context, id int64) error
	ByUser(ctx context.Context, userID int64) ([]Vehicle, error)
	// ByPlate returns every car with this normalised plate, whoever's it is.
	ByPlate(ctx context.Context, norm string) ([]Vehicle, error)
	DeleteByUser(ctx context.Context, userID int64) error
	// ByQRCode returns the car a printed code belongs to.
	ByQRCode(ctx context.Context, code string) (Vehicle, error)
	// SetQRCode gives a car a code, or takes it away ("").
	SetQRCode(ctx context.Context, id int64, code string) error
	// List returns a page of cars with their owners, newest first, and how many match.
	List(ctx context.Context, q VehicleQuery) ([]VehicleRow, int, error)
	Count(ctx context.Context) (int, error)
	// Owners counts the people who registered a car and the distinct plates.
	Owners(ctx context.Context) (people, plates int, err error)
}

// VehicleTarget is the audit target of a car.
func VehicleTarget(id int64) string { return "vehicle:" + strconv.FormatInt(id, 10) }

// Vehicles audit actions.
const (
	ActVehicleAdded   = "vehicles.added"
	ActVehicleChanged = "vehicles.changed"
	ActVehicleRemoved = "vehicles.removed"
)

// VehicleService is the vehicles module: each resident keeps their cars; admins see, find and fix them.
type VehicleService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	// Privacy asks for consent to the registry where the rules want it; nil asks nothing.
	Privacy *PrivacyService
	// Notifier and I18n send the calls' messages; nil sends none.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Messengers answer the bot's dialog at once.
	Messengers Messengers
	// Events hands the core events about cars and calls (bus:vehicle.*) to the modules once the transaction is
	// done; nil: none.
	Events func(ctx context.Context, topic string, payload map[string]any)
	// Limits bounds how many plates a person looks up (PlateLookupsPerHour); nil: no bound beyond the call limits.
	Limits *ratelimit.Limiter
	// PublicURL starts the links the QR codes carry; Secret keys the hashes of blocked outsiders.
	PublicURL string
	Secret    []byte
	// OnDialog is told of an account that started a dialog here, so that others waiting for its text end; nil: none.
	OnDialog func(messenger, externalID string)
	// scans are the outsiders' dialogs in progress after they opened a car's code, by messenger account.
	scans scans
	// dialogs are the bot's "call the owner" dialogs in progress, by messenger account.
	dialogs dialogs
}

// Def is the vehicles module's registry entry: off by default.
func (s *VehicleService) Def() ModuleDef {
	return ModuleDef{Code: VehiclesCode, NameKey: "modules.vehicles.name", DescriptionKey: "modules.vehicles.description",
		Nav: []ModuleNav{{Key: "vehicles", Path: "/my/vehicles", LabelKey: "cabinet.nav.vehicles", Icon: "car"}},
		Purposes: []Purpose{{Code: PurposeVehicles, Category: privacy.CategoryAccount, TitleKey: "privacy.purpose.vehicles.title",
			DescriptionKey: "privacy.purpose.vehicles.about", DataKeys: []string{"privacy.data.plate", "privacy.data.carName"},
			// Without consent the person's cars go: nobody may find them by plate any more.
			OnWithdraw: func(ctx context.Context, userID int64, _ string) error {
				return s.R.Vehicles.DeleteByUser(ctx, userID)
			}}}}
}

func (s *VehicleService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: VehicleTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

// clean checks a car's input and returns it trimmed, with the plate's normalised form.
func cleanVehicle(in VehicleInput) (VehicleInput, string, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Plate = strings.Join(strings.Fields(in.Plate), " ")
	v := validation{}
	norm := plate.Normalize(in.Plate)
	switch {
	case in.Plate == "":
		v.add("plate", "required")
	case !plate.Valid(norm) || utf8.RuneCountInString(in.Plate) > 2*plate.MaxLen:
		v.add("plate", "invalid")
	}
	if utf8.RuneCountInString(in.Name) > MaxVehicleName {
		v.add("name", "too_long")
	}
	return in, norm, v.err()
}

// Mine returns a person's cars, oldest first.
func (s *VehicleService) Mine(ctx context.Context, userID int64) ([]Vehicle, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return nil, err
	}
	return s.R.Vehicles.ByUser(ctx, userID)
}

// Add adds a car of the person's own. The first one may need consent to the registry.
func (s *VehicleService) Add(ctx context.Context, userID int64, in VehicleInput, a Actor) (Vehicle, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return Vehicle{}, err
	}
	in, norm, err := cleanVehicle(in)
	if err != nil {
		return Vehicle{}, err
	}
	if s.Privacy != nil {
		u, err := s.R.Users.Get(ctx, userID)
		if err != nil {
			return Vehicle{}, err
		}
		if err := s.Privacy.Require(ctx, userID, PurposeVehicles, u.Locale); err != nil {
			return Vehicle{}, err
		}
	}
	var out Vehicle
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		mine, err := s.R.Vehicles.ByUser(ctx, userID)
		if err != nil {
			return err
		}
		if len(mine) >= MaxVehiclesPerUser {
			return &ValidationError{Fields: map[string]string{"plate": "too_many_vehicles"}}
		}
		now := s.Now()
		out = Vehicle{UserID: userID, Name: in.Name, Plate: norm, PlateNorm: norm, CreatedAt: now, UpdatedAt: now}
		if err := s.R.Vehicles.Create(ctx, &out); err != nil {
			return takenPlate(err)
		}
		s.carEvent(ctx, VehicleAddedTopic, out)
		return s.audit(ctx, a, ActVehicleAdded, out.ID, map[string]any{"user_id": userID, "plate": norm})
	})
	return out, err
}

// takenPlate turns a duplicate plate into a field error.
func takenPlate(err error) error {
	if errors.Is(err, ErrConflict) {
		return &ValidationError{Fields: map[string]string{"plate": "taken"}}
	}
	return err
}

// Update changes a car of the person's own; another person's car is not found.
func (s *VehicleService) Update(ctx context.Context, userID, id int64, in VehicleInput, a Actor) (Vehicle, error) {
	return s.update(ctx, &userID, id, in, a)
}

// Remove removes a car of the person's own; another person's car is not found.
func (s *VehicleService) Remove(ctx context.Context, userID, id int64, a Actor) error {
	return s.remove(ctx, &userID, id, a)
}

// AdminUpdate changes anyone's car.
func (s *VehicleService) AdminUpdate(ctx context.Context, id int64, in VehicleInput, a Actor) (Vehicle, error) {
	return s.update(ctx, nil, id, in, a)
}

// AdminRemove removes anyone's car.
func (s *VehicleService) AdminRemove(ctx context.Context, id int64, a Actor) error {
	return s.remove(ctx, nil, id, a)
}

func (s *VehicleService) update(ctx context.Context, owner *int64, id int64, in VehicleInput, a Actor) (Vehicle, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return Vehicle{}, err
	}
	in, norm, err := cleanVehicle(in)
	if err != nil {
		return Vehicle{}, err
	}
	var out Vehicle
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		v, err := s.R.Vehicles.Get(ctx, id)
		if err != nil {
			return err
		}
		if owner != nil && v.UserID != *owner {
			return ErrNotFound
		}
		details := map[string]any{"user_id": v.UserID}
		if v.PlateNorm != norm {
			details["plate_from"], details["plate"] = v.PlateNorm, norm
		}
		if v.Name == in.Name && v.PlateNorm == norm {
			out = v
			return nil
		}
		v.Name, v.Plate, v.PlateNorm, v.UpdatedAt = in.Name, norm, norm, s.Now()
		if err := s.R.Vehicles.Update(ctx, v); err != nil {
			return takenPlate(err)
		}
		out = v
		s.carEvent(ctx, VehicleChangedTopic, v)
		return s.audit(ctx, a, ActVehicleChanged, id, details)
	})
	return out, err
}

func (s *VehicleService) remove(ctx context.Context, owner *int64, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		v, err := s.R.Vehicles.Get(ctx, id)
		if err != nil {
			return err
		}
		if owner != nil && v.UserID != *owner {
			return ErrNotFound
		}
		if err := s.R.Vehicles.Delete(ctx, id); err != nil {
			return err
		}
		s.carEvent(ctx, VehicleRemovedTopic, v)
		return s.audit(ctx, a, ActVehicleRemoved, id, map[string]any{"user_id": v.UserID, "plate": v.PlateNorm})
	})
}

// List returns a page of everyone's cars with their owners, for admins. Q is matched against the normalised
// plate and the owner's name.
func (s *VehicleService) List(ctx context.Context, q VehicleQuery) ([]VehicleRow, int, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return nil, 0, err
	}
	q.Q = strings.TrimSpace(q.Q)
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	return s.R.Vehicles.List(ctx, q)
}

// ByPlate returns every car with the plate, in whatever form it was typed.
func (s *VehicleService) ByPlate(ctx context.Context, p string) ([]Vehicle, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return nil, err
	}
	n := plate.Normalize(p)
	if !plate.Valid(n) {
		return []Vehicle{}, nil
	}
	return s.R.Vehicles.ByPlate(ctx, n)
}
