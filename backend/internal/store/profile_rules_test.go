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

func TestPublishedDivesHidesDivesNotYetCommitted(t *testing.T) {
	committed := Dive{ID: 1, UserID: "u", Fields: map[string]any{"logbook": map[string]any{"status": "complete", "site": "Reef"}}}
	waiting := Dive{ID: 2, UserID: "u", Fields: map[string]any{"logbook": map[string]any{"status": "imported", "notes": "private"}}}
	noLogbook := Dive{ID: 3, UserID: "u", Fields: map[string]any{}}

	published := publishedDives([]Dive{committed, waiting, noLogbook})

	if len(published) != 1 || published[0].ID != 1 {
		t.Fatalf("published = %+v, expected only the committed dive", published)
	}
	if published[0].UserID != "" {
		t.Fatalf("published dive still carries the user id")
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
