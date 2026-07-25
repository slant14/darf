package httpx

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// LimitParam parses ?limit with a default and hard maximum (spec: default 20, max 100).
func LimitParam(r *http.Request, def, max int) int {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

// Cursor is an opaque keyset pagination token over (created_at, id). We keyset
// on a stable sort so pages never skip or duplicate rows under concurrent writes.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// Encode renders the cursor as a URL-safe opaque string.
func (c Cursor) Encode() string {
	raw := c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor parses an opaque cursor. An empty string yields a zero cursor and
// no error (meaning "start from the beginning").
func DecodeCursor(s string) (Cursor, bool, error) {
	if s == "" {
		return Cursor{}, false, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, false, ErrBadRequest("invalid cursor")
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return Cursor{}, false, ErrBadRequest("invalid cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return Cursor{}, false, ErrBadRequest("invalid cursor")
	}
	return Cursor{CreatedAt: t, ID: parts[1]}, true, nil
}
