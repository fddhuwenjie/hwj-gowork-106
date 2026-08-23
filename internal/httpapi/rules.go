package httpapi

import (
	"net/http"
	"strconv"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createRule 新建风险规则版本。
func (s *Server) createRule(w http.ResponseWriter, r *http.Request) error {
	var in domain.RuleVersion
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	rv, err := s.d.Rules.Create(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, rv)
	return nil
}

// listRules 规则版本分页。
func (s *Server) listRules(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Rules.List(r.Context(), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.RuleVersion) int64 { return x.ID }))
	return nil
}

// enableRule 启用规则版本。
func (s *Server) enableRule(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	rv, err := s.d.Rules.Enable(r.Context(), id, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, rv)
	return nil
}

// listWarnings 预警分页。
func (s *Server) listWarnings(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	sectionID, _ := strconv.ParseInt(r.URL.Query().Get("section_id"), 10, 64)
	items, err := s.d.Warnings.List(r.Context(), r.URL.Query().Get("status"), sectionID, page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Warning) int64 { return x.ID }))
	return nil
}

// ackWarning 确认预警。
func (s *Server) ackWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	w2, err := s.d.Warnings.Ack(r.Context(), id, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, w2)
	return nil
}

// closeWarning 闭环预警。
func (s *Server) closeWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	w2, err := s.d.Warnings.Close(r.Context(), id, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, w2)
	return nil
}
