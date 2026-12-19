package watchlist

type listResponse struct {
	Items []itemResponse `json:"items"`
}

type itemResponse struct {
	Symbol  string `json:"symbol"`
	AddedAt int64  `json:"addedAt"` // ms since epoch
}

// toListResponse always returns a non-nil slice, so an empty watchlist is [] and never null.
func toListResponse(items []Item) listResponse {
	out := make([]itemResponse, 0, len(items))
	for _, it := range items {
		out = append(out, itemResponse{Symbol: it.Symbol, AddedAt: it.AddedAt.UnixMilli()})
	}
	return listResponse{Items: out}
}
