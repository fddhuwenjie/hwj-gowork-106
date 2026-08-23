// Package httpapi HTTP 处理器与请求/响应模型。
package httpapi

import (
	"context"
	"net/http"

	"icesvc/internal/httpx"
	"icesvc/internal/repository"
)

// actor 从请求头读取操作人。
func actor(r *http.Request) string {
	if a := r.Header.Get("X-Actor"); a != "" {
		return a
	}
	if a := r.URL.Query().Get("actor"); a != "" {
		return a
	}
	return "system"
}

// versionRequest 通用状态推进请求（乐观锁）。
type versionRequest struct {
	Version int64  `json:"version"`
	Actor   string `json:"actor"`
	Reason  string `json:"reason"`
}

func (v *versionRequest) actorOr(r *http.Request) string {
	if v.Actor != "" {
		return v.Actor
	}
	return actor(r)
}

// idemStoreAdapter 将 repository.IdemRepo 适配为 httpx.IdemStore。
type idemStoreAdapter struct{ repo repository.IdemRepo }

func (a idemStoreAdapter) GetIdem(ctx context.Context, scope, key string) (*httpx.IdemRecord, error) {
	rec, err := a.repo.GetIdem(ctx, scope, key)
	if err != nil || rec == nil {
		return nil, err
	}
	return &httpx.IdemRecord{
		RequestHash:  rec.RequestHash,
		ResponseBody: rec.ResponseBody,
		StatusCode:   rec.StatusCode,
	}, nil
}

func (a idemStoreAdapter) SaveIdem(ctx context.Context, scope, key, reqHash, body string, status int) error {
	return a.repo.SaveIdem(ctx, scope, key, reqHash, body, status)
}
