package modules

import (
	"strings"

	"github.com/gofiber/fiber/v3"
)

// Router attaches its middleware to each route it registers, rather than as
// prefix-wide Use() middleware. With Fiber, group middleware is a Use() on
// the path prefix, so an auth guard on "/api/v1" would also run for public
// routes under the same prefix. Router avoids that without changing URLs.
type Router struct {
	base   fiber.Router
	prefix string
	mw     []any
}

func NewRouter(base fiber.Router, mw ...any) Router { return Router{base: base, mw: mw} }

// Group returns a sub-router with an extra path prefix and extra middleware.
func (r Router) Group(prefix string, mw ...any) Router {
	p := r.prefix
	if seg := strings.Trim(prefix, "/"); seg != "" {
		p = strings.TrimRight(p, "/") + "/" + seg
	}
	return Router{base: r.base, prefix: p, mw: append(append([]any{}, r.mw...), mw...)}
}

// With returns the same prefix with extra middleware.
func (r Router) With(mw ...any) Router { return r.Group("", mw...) }

func (r Router) Get(path string, h ...any)    { r.add(fiber.MethodGet, path, h) }
func (r Router) Post(path string, h ...any)   { r.add(fiber.MethodPost, path, h) }
func (r Router) Put(path string, h ...any)    { r.add(fiber.MethodPut, path, h) }
func (r Router) Patch(path string, h ...any)  { r.add(fiber.MethodPatch, path, h) }
func (r Router) Delete(path string, h ...any) { r.add(fiber.MethodDelete, path, h) }

func (r Router) add(method, path string, h []any) {
	chain := append(append([]any{}, r.mw...), h...)
	full := strings.TrimRight(r.prefix, "/") + path
	if full == "" {
		full = "/"
	}
	r.base.Add([]string{method}, full, chain[0], chain[1:]...)
}
