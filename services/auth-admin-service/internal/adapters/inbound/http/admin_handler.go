package httpapi

import "net/http"

func (h *handlers) listGates(r *http.Request) (any, error) {
	reviews, err := h.gates.List(r.Context(), actor(r))
	if err != nil {
		return nil, err
	}
	list := make([]gateResponse, 0, len(reviews))
	for _, review := range reviews {
		g := gateDTO(review.Gate)
		g.ReadURL = review.ReadURL
		list = append(list, g)
	}
	return list, nil
}

func (h *handlers) reviewGate(r *http.Request) (any, error) {
	gate, err := h.pathID(r, "gateID")
	if err != nil {
		return nil, err
	}
	var req decisionRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return nil, h.gates.Review(r.Context(), actor(r), gate, req.Decision)
}
