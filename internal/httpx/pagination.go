package httpx

import (
	"net/http"
	"strconv"

	"icesvc/internal/domain"
)

// MaxLimit 单页最大条数。
const MaxLimit = 100

// Page 分页参数（keyset 稳定分页）。
type Page struct {
	Cursor int64
	Limit  int
}

// ParsePage 从查询参数解析 cursor 与 limit。
func ParsePage(r *http.Request) (Page, error) {
	p := Page{Limit: 50}
	q := r.URL.Query()
	if c := q.Get("cursor"); c != "" {
		n, err := strconv.ParseInt(c, 10, 64)
		if err != nil || n < 0 {
			return Page{}, domain.Validation("cursor 必须为非负整数")
		}
		p.Cursor = n
	}
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n <= 0 {
			return Page{}, domain.Validation("limit 必须为正整数")
		}
		if n > MaxLimit {
			n = MaxLimit
		}
		p.Limit = n
	}
	return p, nil
}

// PageResult 稳定分页响应。
type PageResult[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

// BuildPage 按 limit+1 查询结果构造分页响应，idOf 提取主键。
func BuildPage[T any](rows []T, limit int, idOf func(T) int64) PageResult[T] {
	res := PageResult[T]{Items: rows}
	if len(rows) > limit {
		res.Items = rows[:limit]
		res.HasMore = true
		res.NextCursor = strconv.FormatInt(idOf(rows[limit-1]), 10)
	}
	if res.Items == nil {
		res.Items = []T{}
	}
	return res
}
