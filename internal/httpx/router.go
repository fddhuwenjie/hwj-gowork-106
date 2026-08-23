package httpx

import (
	"net/http"
	"strings"

	"icesvc/internal/domain"
)

// Handler 业务处理器，返回 error 由框架统一转换。
type Handler func(w http.ResponseWriter, r *http.Request) error

// Route 一条路由注册项。
type Route struct {
	Method  string
	Pattern string // 形如 /api/v1/lines/{id}
	Handler Handler
}

// Router 极简路由器，支持 {param} 路径参数。
type Router struct {
	routes []Route
	params map[*http.Request]map[string]string
}

// NewRouter 创建路由器。
func NewRouter() *Router {
	return &Router{params: map[*http.Request]map[string]string{}}
}

// Handle 注册路由。
func (rt *Router) Handle(method, pattern string, h Handler) {
	rt.routes = append(rt.routes, Route{Method: method, Pattern: pattern, Handler: h})
}

// Param 读取路径参数。
func (rt *Router) Param(r *http.Request, name string) string {
	if ps, ok := rt.params[r]; ok {
		return ps[name]
	}
	return ""
}

// ParamID 读取整型路径参数。
func (rt *Router) ParamID(r *http.Request, name string) (int64, error) {
	v := rt.Param(r, name)
	var id int64
	err := scanInt(v, &id)
	if err != nil || id <= 0 {
		return 0, domain.Validation("路径参数 " + name + " 必须为正整数")
	}
	return id, nil
}

func scanInt(s string, out *int64) error {
	var n int64
	if s == "" {
		return domain.Validation("空路径参数")
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return domain.Validation("路径参数必须为数字")
		}
		n = n*10 + int64(ch-'0')
	}
	*out = n
	return nil
}

// ServeHTTP 实现 http.Handler。
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")
	segs := strings.Split(path, "/")
	var methodMismatch bool
	for _, route := range rt.routes {
		psegs := strings.Split(strings.Trim(route.Pattern, "/"), "/")
		if len(psegs) != len(segs) {
			continue
		}
		params := map[string]string{}
		matched := true
		for i, ps := range psegs {
			if strings.HasPrefix(ps, "{") && strings.HasSuffix(ps, "}") {
				params[ps[1:len(ps)-1]] = segs[i]
				continue
			}
			if ps != segs[i] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if route.Method != r.Method {
			methodMismatch = true
			continue
		}
		rt.params[r] = params
		defer delete(rt.params, r)
		if err := route.Handler(w, r); err != nil {
			WriteError(w, err)
		}
		return
	}
	if methodMismatch {
		WriteError(w, domain.New(domain.CodeValidation, "方法不允许"))
		return
	}
	WriteError(w, domain.New(domain.CodeNotFound, "接口不存在"))
}
