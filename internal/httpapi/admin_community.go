package httpapi

import "net/http"

type coverageCountsDTO struct {
	Apartments bool `json:"apartments"`
	Premises   int  `json:"premises"`
	Covered    int  `json:"covered"`
}

type ownershipCountsDTO struct {
	Premises int `json:"premises"`
	Verified int `json:"verified"`
	Pending  int `json:"pending"`
	None     int `json:"none"`
}

// adminCommunity is the admin Overview's community indicators, the headline counts of the coverage and register
// reports: apartments (or every premise, without apartments) with a registered resident and, while Property is on,
// premises by ownership state (null while it is off).
func (h handlerCtx) adminCommunity(w http.ResponseWriter, r *http.Request) {
	s, err := h.api.CommunityReports.Summary(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := struct {
		Coverage  coverageCountsDTO   `json:"coverage"`
		Ownership *ownershipCountsDTO `json:"ownership"`
	}{Coverage: coverageCountsDTO{s.Coverage.Apartments, s.Coverage.Premises, s.Coverage.Covered}}
	if g := s.Register; g != nil {
		out.Ownership = &ownershipCountsDTO{g.Premises, g.Verified, g.Pending, g.None}
	}
	WriteJSON(w, http.StatusOK, out)
}
