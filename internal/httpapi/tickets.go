package httpapi

import (
	"net/http"
	"strconv"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createTicket 作业票申报（幂等）。
func (s *Server) createTicket(w http.ResponseWriter, r *http.Request) error {
	var in domain.Ticket
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	t, err := s.d.Tickets.Create(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, t)
	return nil
}

// listTickets 作业票分页。
func (s *Server) listTickets(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	lineID, _ := strconv.ParseInt(r.URL.Query().Get("line_id"), 10, 64)
	items, err := s.d.Tickets.List(r.Context(), lineID, r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Ticket) int64 { return x.ID }))
	return nil
}

// getTicket 作业票详情。
func (s *Server) getTicket(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	t, err := s.d.Tickets.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

// submitTicket 提交申报。
func (s *Server) submitTicket(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	t, err := s.d.Tickets.Submit(r.Context(), id, req.Version, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

// approveTicket 审批（窗口冲突校核）。
func (s *Server) approveTicket(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	t, err := s.d.Tickets.Approve(r.Context(), id, req.Version, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

// cancelTicket 撤销作业票。
func (s *Server) cancelTicket(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	t, err := s.d.Tickets.Cancel(r.Context(), id, req.Version, req.actorOr(r), req.Reason)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

func (s *Server) idVersion(r *http.Request) (int64, versionRequest, error) {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return 0, versionRequest{}, err
	}
	var req versionRequest
	if err := httpx.Decode(r, &req); err != nil {
		return 0, versionRequest{}, err
	}
	return id, req, nil
}
