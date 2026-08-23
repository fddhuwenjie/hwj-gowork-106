package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"

	"icesvc/internal/domain"
)

// IdemRecord 已保存的幂等响应。
type IdemRecord struct {
	RequestHash  string
	ResponseBody string
	StatusCode   int
}

// IdemStore 幂等存储抽象，由 SQLite 实现。
type IdemStore interface {
	GetIdem(ctx context.Context, scope, key string) (*IdemRecord, error)
	SaveIdem(ctx context.Context, scope, key, reqHash, body string, status int) error
}

// captureWriter 捕获响应以便幂等存储。
type captureWriter struct {
	http.ResponseWriter
	buf    bytes.Buffer
	status int
}

func (w *captureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

// Idempotent 幂等中间件：携带 Idempotency-Key 的重复请求返回首次响应。
func Idempotent(store IdemStore, scope string, next Handler) Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			key = r.URL.Query().Get("idempotency_key")
		}
		if key == "" {
			return next(w, r)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return domain.Validation("读取请求体失败")
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		sum := sha256.Sum256(body)
		reqHash := hex.EncodeToString(sum[:])

		rec, err := store.GetIdem(r.Context(), scope, key)
		if err != nil {
			return err
		}
		if rec != nil {
			if rec.RequestHash != reqHash {
				return domain.Conflict("幂等键已使用但请求体不一致")
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("X-Idempotent-Replay", "true")
			w.WriteHeader(rec.StatusCode)
			_, _ = w.Write([]byte(rec.ResponseBody))
			return nil
		}

		cw := &captureWriter{ResponseWriter: w}
		if err := next(cw, r); err != nil {
			return err
		}
		if cw.status == 0 {
			cw.status = http.StatusOK
		}
		if cw.status < 500 {
			if err := store.SaveIdem(r.Context(), scope, key, reqHash, cw.buf.String(), cw.status); err != nil {
				return err
			}
		}
		return nil
	}
}
