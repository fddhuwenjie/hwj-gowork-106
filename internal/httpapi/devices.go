package httpapi

import (
	"net/http"

	"icesvc/internal/domain"
	"icesvc/internal/httpx"
)

// createDevice 设备建档。
func (s *Server) createDevice(w http.ResponseWriter, r *http.Request) error {
	var in domain.Device
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	d, err := s.d.Devices.Create(r.Context(), &in, actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, d)
	return nil
}

// listDevices 设备分页。
func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.d.Devices.List(r.Context(), page.Cursor, int64(page.Limit)+1)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.BuildPage(items, page.Limit, func(x domain.Device) int64 { return x.ID }))
	return nil
}

// disableDevice 停用设备。
func (s *Server) disableDevice(w http.ResponseWriter, r *http.Request) error {
	return s.setDeviceStatus(w, r, domain.StatusDisabled)
}

// enableDevice 启用设备。
func (s *Server) enableDevice(w http.ResponseWriter, r *http.Request) error {
	return s.setDeviceStatus(w, r, domain.StatusActive)
}

func (s *Server) setDeviceStatus(w http.ResponseWriter, r *http.Request, target string) error {
	id, err := s.router.ParamID(r, "id")
	if err != nil {
		return err
	}
	var req versionRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	d, err := s.d.Devices.SetStatus(r.Context(), id, req.Version, target, req.actorOr(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, d)
	return nil
}
