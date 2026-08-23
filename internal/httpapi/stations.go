package httpapi

import (
	"net/http"
	"strconv"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createStation 气象站建档。
func (s *Server) createStation(w http.ResponseWriter, r *http.Request) error {
	var in domain.Station
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	st, err := s.d.Stations.Create(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, st)
	return nil
}

// listStations 气象站分页。
func (s *Server) listStations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	lineID, _ := strconv.ParseInt(r.URL.Query().Get("line_id"), 10, 64)
	items, err := s.d.Stations.List(r.Context(), lineID, page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Station) int64 { return x.ID }))
	return nil
}

// createObservation 上报覆冰观测。
func (s *Server) createObservation(w http.ResponseWriter, r *http.Request) error {
	var in domain.Observation
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	o, err := s.d.Observations.Record(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, o)
	return nil
}

// listObservations 观测分页（按区段过滤）。
func (s *Server) listObservations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	sectionID, err := strconv.ParseInt(r.URL.Query().Get("section_id"), 10, 64)
	if err != nil || sectionID <= 0 {
		return domain.Validation("必须指定 section_id")
	}
	items, err := s.d.Observations.ListBySection(r.Context(), sectionID, page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Observation) int64 { return x.ID }))
	return nil
}
