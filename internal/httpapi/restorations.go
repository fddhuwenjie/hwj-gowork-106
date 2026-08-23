package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// applyRestoration 复电申请（幂等）。
func (s *Server) applyRestoration(w http.ResponseWriter, r *http.Request) error {
	batchID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Applicant string `json:"applicant"`
		IdemKey   string `json:"idempotency_key"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	rs, err := s.d.Restorations.Apply(r.Context(), batchID, req.Applicant, req.IdemKey, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, rs)
	return nil
}

// listRestorations 复电记录分页。
func (s *Server) listRestorations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Restorations.List(r.Context(), r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Restoration) int64 { return x.ID }))
	return nil
}

// reviewRestoration 复电复核与许可签发（事务 T4）。
func (s *Server) reviewRestoration(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Version  int64  `json:"version"`
		Reviewer string `json:"reviewer"`
		Approve  bool   `json:"approve"`
		Reason   string `json:"reason"`
		Actor    string `json:"actor"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	who := req.Actor
	if who == "" {
		who = actor(r)
	}
	res, err := s.d.Restorations.Review(r.Context(), id, req.Version, req.Reviewer, req.Approve, req.Reason, who)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

// listPermits 许可分页。
func (s *Server) listPermits(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Permits.List(r.Context(), r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Permit) int64 { return x.ID }))
	return nil
}

// revokePermit 撤销许可。
func (s *Server) revokePermit(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	p, err := s.d.Permits.Revoke(r.Context(), id, req.Version, req.actorOr(r), req.Reason)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}
