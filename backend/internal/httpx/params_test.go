package httpx

import (
	"net/http/httptest"
	"testing"
	"time"
)

func limitFor(query string) int {
	return LimitParam(httptest.NewRequest("GET", "/videos?"+query, nil), 20, 100)
}

func TestLimitParam(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  int
		why   string
	}{
		{"", 20, "absent limit falls back to the default"},
		{"limit=50", 50, "a valid limit is honoured"},
		{"limit=500", 100, "an oversized limit is clamped to the maximum"},
		{"limit=0", 20, "zero is not a useful page size"},
		{"limit=-5", 20, "a negative limit falls back"},
		{"limit=abc", 20, "an unparseable limit falls back"},
	} {
		if got := limitFor(tc.query); got != tc.want {
			t.Errorf("LimitParam(%q) = %d, want %d — %s", tc.query, got, tc.want, tc.why)
		}
	}
}

func TestCursorRoundTrip(t *testing.T) {
	// Nanosecond precision must survive: it is part of the keyset sort order.
	original := Cursor{
		CreatedAt: time.Date(2026, 7, 20, 15, 4, 5, 123456789, time.UTC),
		ID:        "9f1c1f2e-0f2a-4d3b-8c1a-1b2c3d4e5f60",
	}

	decoded, ok, err := DecodeCursor(original.Encode())
	if err != nil {
		t.Fatalf("DecodeCursor: %v", err)
	}
	if !ok {
		t.Fatal("a non-empty cursor should decode as present")
	}
	if !decoded.CreatedAt.Equal(original.CreatedAt) {
		t.Errorf("created_at = %v, want %v", decoded.CreatedAt, original.CreatedAt)
	}
	if decoded.ID != original.ID {
		t.Errorf("id = %q, want %q", decoded.ID, original.ID)
	}
}

func TestDecodeCursorEmptyMeansStartOfList(t *testing.T) {
	c, ok, err := DecodeCursor("")
	if err != nil {
		t.Fatalf("an empty cursor is not an error, got %v", err)
	}
	if ok {
		t.Error("an empty cursor should report absent")
	}
	if !c.CreatedAt.IsZero() || c.ID != "" {
		t.Errorf("empty cursor should decode to the zero value, got %+v", c)
	}
}

func TestDecodeCursorRejectsTamperedInput(t *testing.T) {
	for _, s := range []string{
		"!!!not-base64!!!",
		"bm8tc2VwYXJhdG9y",             // valid base64, no "|" separator
		"bm90LWEtdGltZXxzb21lLWlk",     // separator present, unparseable timestamp
	} {
		if _, _, err := DecodeCursor(s); err == nil {
			t.Errorf("DecodeCursor(%q) accepted a malformed cursor", s)
		}
	}
}

func TestEncodedCursorIsURLSafe(t *testing.T) {
	enc := Cursor{CreatedAt: time.Now().UTC(), ID: "abc/def+ghi"}.Encode()
	for _, r := range enc {
		if r == '+' || r == '/' || r == '=' {
			t.Fatalf("cursor %q contains %q, which needs escaping in a query string", enc, r)
		}
	}
}
