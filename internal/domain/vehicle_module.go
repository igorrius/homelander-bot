package domain

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/plate"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// What installed modules get of the Vehicles module (#344): the plate rule, a lookup and calls on their own behalf
// (manifest "vehicles": {read, call}), and the core events bus:vehicle.*. A module sees owners as user ids and
// premises, never names or phones.

// The core events about cars and calls; a module hears them with vehicles.read.
const (
	// VehicleAddedTopic, VehicleChangedTopic and VehicleRemovedTopic: {vehicle, user, plate, plate_norm}.
	VehicleAddedTopic   = "vehicle.added"
	VehicleChangedTopic = "vehicle.changed"
	VehicleRemovedTopic = "vehicle.removed"
	// VehicleCallTopic: {call, plate_norm, reason, event (created, answered, declined, escalated, expired), state,
	// answer, owners, module (the module that called, or ""), outsider (called by the car's QR code from outside)}.
	VehicleCallTopic = "vehicle.call"
)

// ActVehicleLookup is a module looking a plate up.
const ActVehicleLookup = "vehicles.lookup"

// carEvent hands a car's event to the modules once the transaction is done.
func (s *VehicleService) carEvent(ctx context.Context, topic string, v Vehicle) {
	s.event(ctx, topic, map[string]any{"vehicle": v.ID, "user": v.UserID, "plate": v.Plate, "plate_norm": v.PlateNorm})
}

// callEvent hands a call's event to the modules once the transaction is done. answer is the owner's answer that
// caused it, if any.
func (s *VehicleService) callEvent(ctx context.Context, c VehicleCall, event string, answer *CallTarget) {
	owners := make([]int64, 0, len(c.Targets))
	for _, t := range c.Targets {
		owners = append(owners, t.UserID)
	}
	p := map[string]any{"call": c.ID, "plate_norm": c.PlateNorm, "reason": c.Reason, "event": event, "state": c.State,
		"answer": "", "owners": owners, "module": c.CallerModule, "outsider": c.Outsider}
	if answer != nil {
		p["answer"], p["by"] = answer.Answer, answer.UserID
	}
	s.event(ctx, VehicleCallTopic, p)
}

func (s *VehicleService) event(ctx context.Context, topic string, payload map[string]any) {
	if s.Events == nil {
		return
	}
	events := s.Events
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), topic, payload) })
}

// PlateOwner is an owner of a plate as a module sees them.
type PlateOwner struct {
	User     int64   `json:"user"`
	Vehicle  int64   `json:"vehicle"`
	Premises []int64 `json:"premises"`
}

// LookupForModule returns who registered a plate, for a module with vehicles.read; every lookup is audited.
func (s *VehicleService) LookupForModule(ctx context.Context, module, p string) (string, []PlateOwner, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return "", nil, err
	}
	norm := plate.Normalize(p)
	if !plate.Valid(norm) {
		return "", nil, &ValidationError{Fields: map[string]string{"plate": "invalid"}}
	}
	cars, err := s.R.Vehicles.ByPlate(ctx, norm)
	if err != nil {
		return "", nil, err
	}
	out := make([]PlateOwner, 0, len(cars))
	for _, c := range cars {
		rs, err := s.R.Residencies.ListByUser(ctx, c.UserID)
		if err != nil {
			return "", nil, err
		}
		o := PlateOwner{User: c.UserID, Vehicle: c.ID, Premises: []int64{}}
		for _, r := range rs {
			o.Premises = append(o.Premises, r.PremiseID)
		}
		out = append(out, o)
	}
	a := ModuleActor(module)
	err = s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorService: a.Service, Action: ActVehicleLookup, Target: "plate:" + norm,
		Details: map[string]any{"plate": norm, "owners": len(out)}})
	return norm, out, err
}

// moduleCaller is how owners see a call a module made: its name in their language (or any), else its code.
func (s *VehicleService) moduleCaller(ctx context.Context, code, loc string) string {
	m, err := s.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return code
	}
	if n := m.Manifest.Name[loc]; n != "" {
		return n
	}
	for _, k := range slices.Sorted(maps.Keys(m.Manifest.Name)) {
		if n := m.Manifest.Name[k]; n != "" {
			return n
		}
	}
	return code
}

// vehiclesNormalize is vehicles.normalize(plate): {plate_norm, valid}.
func (run *moduleRun) vehiclesNormalize(args []json.RawMessage) (json.RawMessage, error) {
	var p string
	if err := arg(args, 0, &p); err != nil {
		return nil, err
	}
	norm := plate.Normalize(p)
	return ok(map[string]any{"plate_norm": norm, "valid": plate.Valid(norm)})
}

// vehicleService is the Vehicles module for a module's call, or a refusal.
func (run *moduleRun) vehicleService(ctx context.Context, need bool, perm string) (*VehicleService, error) {
	if !need {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module do this (vehicles.%s)", perm)
	}
	s := run.rt.Vehicles
	if s == nil {
		return nil, modrt.Refuse("unavailable", "the Vehicles module is not available on this server")
	}
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil {
		return nil, err
	} else if !on {
		return nil, modrt.Refuse("module_disabled", "the Vehicles module is off")
	}
	return s, nil
}

// vehiclesLookup is vehicles.lookup(plate): {registered, plate_norm, owners: [{user, vehicle, premises}]}.
func (run *moduleRun) vehiclesLookup(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	s, err := run.vehicleService(ctx, run.mod.Manifest.Vehicles.Read, "read")
	if err != nil {
		return nil, err
	}
	var p string
	if err := arg(args, 0, &p); err != nil {
		return nil, err
	}
	norm, owners, err := s.LookupForModule(ctx, run.mod.Code, p)
	var ve *ValidationError
	if errors.As(err, &ve) {
		return nil, modrt.Refuse("invalid", "%q is not a plate: 2 to 16 letters and digits", p)
	}
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"registered": len(owners) > 0, "plate_norm": norm, "owners": owners})
}

// vehiclesCall is vehicles.call(plate, reason, note?): {called, call, owners} or {called: false, reason}.
func (run *moduleRun) vehiclesCall(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	s, err := run.vehicleService(ctx, run.mod.Manifest.Vehicles.Call, "call")
	if err != nil {
		return nil, err
	}
	var in CallInput
	if err := arg(args, 0, &in.Plate); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &in.Reason); err != nil {
		return nil, err
	}
	if len(args) > 2 {
		if err := arg(args, 2, &in.Note); err != nil {
			return nil, err
		}
	}
	if run.test != nil {
		// Nothing is sent in a test: say whom it would reach.
		cars, err := s.R.Vehicles.ByPlate(ctx, plate.Normalize(in.Plate))
		if err != nil {
			return nil, err
		}
		return ok(map[string]any{"called": len(cars) > 0, "test": true, "owners": len(cars)})
	}
	if run.mod.Shadow {
		run.log("info", "shadow mode: the owners of "+in.Plate+" would have been called", map[string]any{"plate": in.Plate})
		return ok(map[string]any{"called": false, "shadow": true})
	}
	c, err := s.CallFromModule(ctx, run.mod.Code, in)
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		for field, reason := range ve.Fields {
			if field == "plate" && reason == CallNotRegistered {
				return ok(map[string]any{"called": false, "reason": CallNotRegistered})
			}
			return nil, modrt.Refuse("invalid", "%s: %s (reasons: blocking, touched, lights, alarm, other; other needs a note up to %d characters)",
				field, reason, MaxCallNote)
		}
	case errors.Is(err, ErrRateLimited):
		return ok(map[string]any{"called": false, "reason": "limited"})
	case err != nil:
		return nil, err
	}
	return ok(map[string]any{"called": true, "call": c.ID, "owners": len(c.Targets)})
}
