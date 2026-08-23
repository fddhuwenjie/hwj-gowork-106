package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createLine 线路建档。
func (s *Server) createLine(w http.ResponseWriter, r *http.Request) error {
	var in domain.Line
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	l, err := s.d.Lines.Create(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, l)
	return nil
}

// listLines 线路分页。
func (s *Server) listLines(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Lines.List(r.Context(), r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(l domain.Line) int64 { return l.ID }))
	return nil
}

// getLine 线路详情。
func (s *Server) getLine(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	l, err := s.d.Lines.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, l)
	return nil
}

// disableLine 停用线路。
func (s *Server) disableLine(w http.ResponseWriter, r *http.Request) error {
	return s.setLineStatus(w, r, domain.StatusDisabled)
}

// enableLine 启用线路。
func (s *Server) enableLine(w http.ResponseWriter, r *http.Request) error {
	return s.setLineStatus(w, r, domain.StatusActive)
}

func (s *Server) setLineStatus(w http.ResponseWriter, r *http.Request, target string) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req versionRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	l, err := s.d.Lines.SetStatus(r.Context(), id, req.Version, target, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, l)
	return nil
}
