// Package pgtype holds column types that database/sql + pgx do not map to Go
// out of the box when scanning through GORM: jsonb and text[].
package pgtype

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// JSON is a jsonb column kept as raw bytes. It marshals as embedded JSON.
type JSON []byte

func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return string(j), nil
}

func (j *JSON) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = JSON(v)
	default:
		return fmt.Errorf("pgtype.JSON: cannot scan %T", src)
	}
	return nil
}

func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}

func (j *JSON) UnmarshalJSON(b []byte) error {
	*j = append((*j)[:0], b...)
	return nil
}

// JSONOrEmpty returns j, or "{}" when unset, for NOT NULL DEFAULT '{}' columns.
func (j JSON) OrEmptyObject() JSON {
	if len(j) == 0 || string(j) == "null" {
		return JSON("{}")
	}
	return j
}

// TextArray is a text[] / citext[] column.
type TextArray []string

// Value renders a Postgres array literal with every element quoted.
func (a TextArray) Value() (driver.Value, error) {
	if a == nil {
		return "{}", nil
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

func (a *TextArray) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case nil:
		*a = nil
		return nil
	case []byte:
		s = string(v)
	case string:
		s = v
	default:
		return fmt.Errorf("pgtype.TextArray: cannot scan %T", src)
	}
	out, err := parseArray(s)
	if err != nil {
		return err
	}
	*a = out
	return nil
}

// parseArray parses a one-dimensional Postgres array literal.
func parseArray(s string) ([]string, error) {
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, fmt.Errorf("pgtype.TextArray: invalid literal %q", s)
	}
	body := s[1 : len(s)-1]
	out := []string{}
	if body == "" {
		return out, nil
	}
	var cur strings.Builder
	inQuotes, quoted := false, false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case inQuotes && ch == '\\' && i+1 < len(body):
			i++
			cur.WriteByte(body[i])
		case ch == '"':
			inQuotes = !inQuotes
			quoted = true
		case ch == ',' && !inQuotes:
			out = append(out, element(cur.String(), quoted))
			cur.Reset()
			quoted = false
		default:
			cur.WriteByte(ch)
		}
	}
	out = append(out, element(cur.String(), quoted))
	return out, nil
}

func element(s string, quoted bool) string {
	if !quoted && strings.EqualFold(s, "NULL") {
		return ""
	}
	return s
}

// MarshalJSON keeps nil slices as [] for clients.
func (a TextArray) MarshalJSON() ([]byte, error) {
	if a == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(a))
}
