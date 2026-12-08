// Package pagination implements offset paging without COUNT(*): we fetch
// limit+1 rows and report has_more. COUNT on large tenant tables is expensive
// and rarely needed by a POS/back-office UI.
//
// For terminal sync use change_seq cursors instead (see catalog "changes").
package pagination

import "github.com/gofiber/fiber/v3"

const (
	DefaultLimit = 50
	MaxLimit     = 200
)

type Params struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

func (p Params) Offset() int { return (p.Page - 1) * p.Limit }

// FetchLimit is the LIMIT to send to SQL (one extra row detects has_more).
func (p Params) FetchLimit() int { return p.Limit + 1 }

type Meta struct {
	Page    int  `json:"page"`
	Limit   int  `json:"limit"`
	HasMore bool `json:"has_more"`
}

// FromQuery reads ?page=&limit= with sane bounds.
func FromQuery(c fiber.Ctx) Params {
	p := Params{
		Page:  fiber.Query[int](c, "page", 1),
		Limit: fiber.Query[int](c, "limit", DefaultLimit),
	}
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Limit < 1 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}
	return p
}

// Trim cuts the extra row and builds the meta.
func Trim[T any](rows []T, p Params) ([]T, Meta) {
	more := len(rows) > p.Limit
	if more {
		rows = rows[:p.Limit]
	}
	if rows == nil {
		rows = []T{}
	}
	return rows, Meta{Page: p.Page, Limit: p.Limit, HasMore: more}
}
