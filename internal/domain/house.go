package domain

import (
	"context"
	"time"
)

// LocalizedText maps a locale ("uk", "en") to text entered by an admin.
type LocalizedText map[string]string

// House is one building (or one section of a big building).
type House struct {
	ID        int64
	Name      string
	Address   string
	Latitude  *float64
	Longitude *float64
	Floors    *int
	Kind      HouseKind
	SortOrder int
	Archived  bool
}

// ResidencyStatus is a dictionary entry such as owner or tenant.
type ResidencyStatus struct {
	ID        int64
	Code      string
	Names     LocalizedText
	SortOrder int
	Archived  bool
	// AutoLabel: the system keeps a label for this status on every person
	// with a residency of it (see SyncStatusLabels).
	AutoLabel bool
}

// Residency ties a user to a premise with a status.
type Residency struct {
	ID        int64
	UserID    int64
	PremiseID int64
	StatusID  int64
	CreatedAt time.Time
	// Read from the premise; not written.
	HouseID     int64 // 0 = a community premise
	Number      string
	PremiseType PremiseType
	Floor       *int
	// EntranceID is the premise's entrance (0 = none), with its number and name.
	EntranceID     int64
	EntranceNumber int
	EntranceName   string
	// ProxyStatusID is the owner status a checked power of attorney adds on top of the person's own
	// (0 = none); set by WithProxyRights, never stored.
	ProxyStatusID int64
}

// TypeCount is how many premises of one type a house has, and how many of
// them have residents.
type TypeCount struct {
	Total         int
	WithResidents int
}

// HouseStats summarises who lives in a house. Only residents who are pending
// approval, awaiting activation or active are counted.
type HouseStats struct {
	People            int
	ByResidencyStatus map[int64]int
	ByUserStatus      map[UserStatus]int
	ByType            map[PremiseType]TypeCount
	// ByEntrance counts premises per entrance, by number; empty for a house without entrances.
	ByEntrance []EntranceStats
}

// HouseRepo stores houses.
type HouseRepo interface {
	Create(ctx context.Context, h *House) error
	Update(ctx context.Context, h *House) error
	Get(ctx context.Context, id int64) (House, error)
	List(ctx context.Context, includeArchived bool) ([]House, error)
	Stats(ctx context.Context, houseID int64) (HouseStats, error)
}

// StatusRepo stores residency statuses.
type StatusRepo interface {
	Create(ctx context.Context, s *ResidencyStatus) error
	Update(ctx context.Context, s *ResidencyStatus) error
	Get(ctx context.Context, id int64) (ResidencyStatus, error)
	List(ctx context.Context, includeArchived bool) ([]ResidencyStatus, error)
}

// ResidencyRepo stores residencies.
type ResidencyRepo interface {
	Create(ctx context.Context, r *Residency) error
	Update(ctx context.Context, r *Residency) error
	Get(ctx context.Context, id int64) (Residency, error)
	Delete(ctx context.Context, id int64) error
	ListByUser(ctx context.Context, userID int64) ([]Residency, error)
	// List returns every residency, by user and id.
	List(ctx context.Context) ([]Residency, error)
}
