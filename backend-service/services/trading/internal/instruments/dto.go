package instruments

// Response types for GET /v1/instruments (specs/002-home-list/dtos.md §2). They are kept
// apart from the domain types so the JSON contract can't change by accident.

type listResponse struct {
	Items          []itemResponse `json:"items"`
	MostActiveAsOf *int64         `json:"mostActiveAsOf"` // ms since epoch, or null
	Warnings       []string       `json:"warnings"`       // never null
}

type itemResponse struct {
	Symbol     string              `json:"symbol"`
	Section    Section             `json:"section"`
	MostActive *mostActiveResponse `json:"mostActive"` // null when not ranked
}

type mostActiveResponse struct {
	Rank       int   `json:"rank"`
	Volume     int64 `json:"volume"`
	TradeCount int64 `json:"tradeCount"`
}

func toResponse(l List) listResponse {
	items := make([]itemResponse, len(l.Items))
	for i, it := range l.Items {
		items[i] = itemResponse{Symbol: it.Symbol, Section: it.Section}
		if m := it.MostActive; m != nil {
			items[i].MostActive = &mostActiveResponse{Rank: m.Rank, Volume: m.Volume, TradeCount: m.TradeCount}
		}
	}

	res := listResponse{Items: items, Warnings: []string{}}
	if l.Warnings != nil {
		res.Warnings = l.Warnings
	}
	if l.MostActiveAsOf != nil {
		ms := l.MostActiveAsOf.UnixMilli()
		res.MostActiveAsOf = &ms
	}
	return res
}
