package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createSection 区段建档。
func (s *Server) createSection(w http.ResponseWriter, r *http.Request) error {
	lineID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var in domain.Section
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	sec, err := s.d.Topology.AddSection(r.Context(), lineID, &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, sec)
	return nil
}

// listSections 区段分页。
func (s *Server) listSections(w http.ResponseWriter, r *http.Request) error {
	lineID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Topology.ListSections(r.Context(), lineID, page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Section) int64 { return x.ID }))
	return nil
}

// disableSection 停用区段。
func (s *Server) disableSection(w http.ResponseWriter, r *http.Request) error {
	return s.setSectionStatus(w, r, domain.StatusDisabled)
}

// enableSection 启用区段。
func (s *Server) enableSection(w http.ResponseWriter, r *http.Request) error {
	return s.setSectionStatus(w, r, domain.StatusActive)
}

func (s *Server) setSectionStatus(w http.ResponseWriter, r *http.Request, target string) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req versionRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	sec, err := s.d.Topology.SetSectionStatus(r.Context(), id, req.Version, target, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, sec)
	return nil
}

// createCircuit 回路建档。
func (s *Server) createCircuit(w http.ResponseWriter, r *http.Request) error {
	lineID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var in domain.Circuit
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	c, err := s.d.Topology.CreateCircuit(r.Context(), lineID, &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, c)
	return nil
}

// listCircuits 回路列表。
func (s *Server) listCircuits(w http.ResponseWriter, r *http.Request) error {
	lineID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.d.Topology.ListCircuits(r.Context(), lineID)
	if err != nil {
		return err
	}
	if items == nil {
		items = []domain.Circuit{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}
