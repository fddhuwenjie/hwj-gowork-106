package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
	"icesvc/internal/service"
)

// unfinishedSections 计划融冰未完成区段。
func (s *Server) unfinishedSections(w http.ResponseWriter, r *http.Request) error {
	items, err := s.d.Queries.UnfinishedSections(r.Context())
	if err != nil {
		return err
	}
	if items == nil {
		items = []service.UnfinishedSectionItem{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// deviceConflicts 设备冲突查询。
func (s *Server) deviceConflicts(w http.ResponseWriter, r *http.Request) error {
	from, to, err := parseRange(r)
	if err != nil {
		return err
	}
	items, err := s.d.Queries.DeviceConflicts(r.Context(), from, to)
	if err != nil {
		return err
	}
	if items == nil {
		items = []service.DeviceConflictItem{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// icingTrend 覆冰连续增长趋势。
func (s *Server) icingTrend(w http.ResponseWriter, r *http.Request) error {
	sectionID, err := strconv.ParseInt(r.URL.Query().Get("section_id"), 10, 64)
	if err != nil || sectionID <= 0 {
		return domain.Validation("必须指定 section_id")
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := s.d.Queries.IcingTrend(r.Context(), sectionID, limit)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

// expiringMeasures 隔离措施即将失效任务。
func (s *Server) expiringMeasures(w http.ResponseWriter, r *http.Request) error {
	within, _ := strconv.Atoi(r.URL.Query().Get("within_hours"))
	items, err := s.d.Queries.ExpiringMeasures(r.Context(), within)
	if err != nil {
		return err
	}
	if items == nil {
		items = []service.ExpiringMeasureItem{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// restorationGaps 复电前置条件缺口。
func (s *Server) restorationGaps(w http.ResponseWriter, r *http.Request) error {
	items, err := s.d.Queries.RestorationGaps(r.Context())
	if err != nil {
		return err
	}
	if items == nil {
		items = []service.RestorationGapItem{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// listJobs 后台作业记录分页。
func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Repos.Jobs.List(r.Context(), r.URL.Query().Get("status"), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.JobRun) int64 { return x.ID }))
	return nil
}

func parseRange(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()
	from := time.Time{}
	to := time.Time{}
	if v := q.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return from, to, domain.Validation("from 必须为 RFC3339 时间")
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return from, to, domain.Validation("to 必须为 RFC3339 时间")
		}
		to = t
	}
	if from.IsZero() {
		from = time.Now().UTC().Add(-24 * time.Hour)
	}
	if to.IsZero() {
		to = time.Now().UTC().Add(7 * 24 * time.Hour)
	}
	return from, to, nil
}
