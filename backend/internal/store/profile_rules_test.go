package store

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStringOrExistingClearsWhenKeyIsPresent(t *testing.T) {
	if got := stringOrExisting(map[string]any{"public_slug": ""}, "public_slug", "old-slug"); got != "" {
		t.Fatalf("present empty value: got %q, expected it to clear the old value", got)
	}
	if got := stringOrExisting(map[string]any{"public_slug": "new"}, "public_slug", "old-slug"); got != "new" {
		t.Fatalf("present value: got %q", got)
	}
	if got := stringOrExisting(map[string]any{}, "public_slug", "old-slug"); got != "old-slug" {
		t.Fatalf("absent key: got %q, expected the existing value", got)
	}
	if got := stringOrExisting(map[string]any{"public_slug": nil}, "public_slug", "old-slug"); got != "old-slug" {
		t.Fatalf("null value: got %q, expected the existing value", got)
	}
}

func TestTruncateTextReturnsValidUTF8(t *testing.T) {
	if got := truncateText("Mozilla\xff/5.0", 255); !utf8.ValidString(got) || got != "Mozilla/5.0" {
		t.Fatalf("short value with invalid byte: got %q", got)
	}
	long := "x" + strings.Repeat("ü", 200)
	got := truncateText(long, 255)
	if !utf8.ValidString(got) || len(got) > 255 || len(got) < 254 {
		t.Fatalf("long value: got %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
	if got := truncateText("x"+strings.Repeat("a", 300)+"\xff", 255); len(got) != 255 {
		t.Fatalf("long value with a late invalid byte was cut to %d bytes, expected 255", len(got))
	}
}
