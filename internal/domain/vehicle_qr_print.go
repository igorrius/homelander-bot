package domain

import "context"

// The ready layouts of a car's QR code, each an A4 page to print and cut.
const (
	CarQRCard    = "card"    // one card for under the windshield
	CarQRSticker = "sticker" // one small sticker
	CarQRSheet   = "sheet"   // a page of the same stickers
)

// CarQRPrint is what a printed layout needs. It names neither the car's owner nor the community.
type CarQRPrint struct {
	Layout string
	Link   string // what the code carries
	Plate  string // the normalised plate, printed so that codes of several cars are not mixed up
	Lang   string
}

// MyQRPrint is a layout of a person's own car's code; ErrNotFound when the car has no code.
func (s *VehicleService) MyQRPrint(ctx context.Context, userID, id int64, layout, lang string) (CarQRPrint, error) {
	if layout != CarQRCard && layout != CarQRSticker && layout != CarQRSheet {
		return CarQRPrint{}, &ValidationError{Fields: map[string]string{"layout": "invalid"}}
	}
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return CarQRPrint{}, err
	}
	if on, err := s.QROn(ctx); err != nil {
		return CarQRPrint{}, err
	} else if !on {
		return CarQRPrint{}, ErrForbidden
	}
	v, err := s.R.Vehicles.Get(ctx, id)
	if err != nil {
		return CarQRPrint{}, err
	}
	if v.UserID != userID || v.QRCode == "" {
		return CarQRPrint{}, ErrNotFound
	}
	return CarQRPrint{Layout: layout, Link: s.QRLink(v), Plate: v.PlateNorm, Lang: lang}, nil
}
