package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// activateTicket 窗口隔离与作业启用（事务 T1）。
func (s *Server) activateTicket(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	t, err := s.d.Batches.Activate(r.Context(), id, req.Version, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

// sealBatch 融冰封存（事务 T2，幂等）。
func (s *Server) sealBatch(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Version int64  `json:"version"`
		Actor   string `json:"actor"`
		IdemKey string `json:"idempotency_key"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	who := req.Actor
	if who == "" {
		who = actor(r)
	}
	b, err := s.d.Batches.Seal(r.Context(), id, req.Version, who, req.IdemKey)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, b)
	return nil
}

// listBatches 批次分页。
func (s *Server) listBatches(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Batches.List(r.Context(), r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Batch) int64 { return x.ID }))
	return nil
}

// getBatch 批次详情（含快照）。
func (s *Server) getBatch(w http.ResponseWriter, r *http.Request) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	b, err := s.d.Batches.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, b)
	return nil
}

// addReading 追加巡检读数。
func (s *Server) addReading(w http.ResponseWriter, r *http.Request) error {
	batchID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var in domain.Reading
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	rd, err := s.d.Batches.AddReading(r.Context(), batchID, &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, rd)
	return nil
}

// listReadings 批次读数列表。
func (s *Server) listReadings(w http.ResponseWriter, r *http.Request) error {
	batchID, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.d.Batches.Readings(r.Context(), batchID)
	if err != nil {
		return err
	}
	if items == nil {
		items = []domain.Reading{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// finishBatch 融冰封存与巡检复测（事务 T3）。
func (s *Server) finishBatch(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	b, err := s.d.Batches.Finish(r.Context(), id, req.Version, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, b)
	return nil
}

// failBatch 标记批次失败（进入重试队列）。
func (s *Server) failBatch(w http.ResponseWriter, r *http.Request) error {
	id, req, err := s.idVersion(r)
	if err != nil {
		return err
	}
	b, err := s.d.Batches.Fail(r.Context(), id, req.Version, req.actorOr(r), req.Reason, s.d.JobMaxAttempts)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, b)
	return nil
}
