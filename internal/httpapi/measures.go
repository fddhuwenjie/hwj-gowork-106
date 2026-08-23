package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createMeasure 布置接地/隔离措施。
func (s *Server) createMeasure(w http.ResponseWriter, r *http.Request) error {
	ticketID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var in domain.Measure
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	m, err := s.d.Measures.Add(r.Context(), ticketID, &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, m)
	return nil
}

// listMeasures 票措施列表。
func (s *Server) listMeasures(w http.ResponseWriter, r *http.Request) error {
	ticketID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.d.Measures.ListByTicket(r.Context(), ticketID)
	if err != nil {
		return err
	}
	if items == nil {
		items = []domain.Measure{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// confirmMeasure 确认措施。
func (s *Server) confirmMeasure(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Version     int64  `json:"version"`
		ConfirmedBy string `json:"confirmed_by"`
		Actor       string `json:"actor"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	who := req.Actor
	if who == "" {
		who = actor(r)
	}
	m, err := s.d.Measures.Confirm(r.Context(), id, req.Version, req.ConfirmedBy, who)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, m)
	return nil
}
