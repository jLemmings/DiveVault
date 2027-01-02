package migrations

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/jlemmings/divevault/backend/internal/store"
)

func insertTestDive(t *testing.T, ctx context.Context, db *store.DB, userID string, diveUID string, status string) {
	t.Helper()
	payload := map[string]any{
		"vendor": "v", "product": "p", "dive_uid": diveUID, "raw_sha256": diveUID, "raw_data_b64": "AA==",
		"started_at": "2026-01-01T10:00:00", "duration_seconds": 1800.0, "max_depth_m": 18.0,
		"fields": map[string]any{"logbook": map[string]any{"status": status, "site": "Reef", "notes": "private notes"}},
	}
	if inserted, err := db.InsertDiveRecord(ctx, userID, payload); err != nil || !inserted {
		t.Fatalf("insert dive %s: inserted=%v err=%v", diveUID, inserted, err)
	}
}

func enablePublicProfile(t *testing.T, ctx context.Context, db *store.DB, userID string, slug string) {
	t.Helper()
	if _, err := db.SaveUserProfile(ctx, userID, map[string]any{"name": "Diver", "public_dives_enabled": true, "public_slug": slug}); err != nil {
		t.Fatalf("enable public profile: %v", err)
	}
}

func TestPublicProfileShowsOnlyCommittedDives(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_public_dives", "public-dives@example.test")
	insertTestDive(t, ctx, db, user.ID, "committed", "complete")
	insertTestDive(t, ctx, db, user.ID, "waiting", "imported")
	enablePublicProfile(t, ctx, db, user.ID, "public-diver")

	profile, dives, total, err := db.PublicProfile(ctx, "public-diver", 500)
	if err != nil || profile == nil {
		t.Fatalf("public profile: profile=%v err=%v", profile, err)
	}
	if len(dives) != 1 || total != 1 {
		t.Fatalf("public dives = %d (total %d), expected only the committed dive", len(dives), total)
	}
	if status := dives[0].Fields.Logbook.Status; status != "complete" {
		t.Fatalf("published dive status = %v", status)
	}
}

func TestPublicProfileHiddenForDeactivatedUser(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_deactivated", "deactivated@example.test")
	enablePublicProfile(t, ctx, db, user.ID, "deactivated-diver")
	inactive := false
	if _, err := db.UpdateAuthUser(ctx, user.ID, store.AuthUserPatch{IsActive: &inactive}); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}

	profile, _, _, err := db.PublicProfile(ctx, "deactivated-diver", 500)
	if err != nil {
		t.Fatalf("public profile: %v", err)
	}
	if profile != nil {
		t.Fatalf("deactivated user's public profile is still served: %v", profile)
	}
}

func TestSaveUserProfileClearsPublicSlug(t *testing.T) {
	db, ctx := migratedTestDB(t)
	first := createTestUser(t, ctx, db, "user_slug_owner", "slug-owner@example.test")
	second := createTestUser(t, ctx, db, "user_slug_next", "slug-next@example.test")
	enablePublicProfile(t, ctx, db, first.ID, "shared-slug")

	profile, err := db.SaveUserProfile(ctx, first.ID, map[string]any{"public_dives_enabled": false, "public_slug": ""})
	if err != nil {
		t.Fatalf("clear slug: %v", err)
	}
	if profile["public_slug"] != "" {
		t.Fatalf("public_slug = %v, expected it to be cleared", profile["public_slug"])
	}
	if profile["name"] != "Diver" {
		t.Fatalf("name = %v, expected an absent key to keep the stored value", profile["name"])
	}
	// The released slug can now be taken by someone else.
	enablePublicProfile(t, ctx, db, second.ID, "shared-slug")
}

// A slug held by another user violates a unique index; the handler maps
// invalid-data errors to 400 through ctx.Fail instead of 503.
func TestSaveUserProfileDuplicateSlugIsInvalidData(t *testing.T) {
	db, ctx := migratedTestDB(t)
	first := createTestUser(t, ctx, db, "user_slug_a", "slug-a@example.test")
	second := createTestUser(t, ctx, db, "user_slug_b", "slug-b@example.test")
	enablePublicProfile(t, ctx, db, first.ID, "taken-slug")

	_, err := db.SaveUserProfile(ctx, second.ID, map[string]any{"public_dives_enabled": true, "public_slug": "taken-slug"})
	if err == nil {
		t.Fatalf("expected the duplicate slug to be rejected")
	}
	if !store.IsInvalidDataError(err) {
		t.Fatalf("duplicate slug error = %v, expected an invalid-data error", err)
	}
}

func TestPublicProfileLeavesOutPrivateAndUnknownFields(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_public_fields", "public-fields@example.test")
	payload := map[string]any{
		"vendor": "Shearwater", "product": "Perdix", "dive_uid": "uid-secret", "raw_sha256": "sha-secret", "raw_data_b64": "AA==",
		"fingerprint_hex": "fp-secret", "started_at": "2026-01-01T10:00:00", "duration_seconds": 1800.0, "max_depth_m": 18.0,
		"samples": []any{map[string]any{"time_seconds": 10.0, "depth_m": 5.0}},
		"fields": map[string]any{
			"future_internal_field": map[string]any{"token": "nested-secret"},
			"logbook": map[string]any{
				"status": "complete", "site": "Reef", "buddy": "Kai",
				"equipment_ids":      []any{"reg-1"},
				"equipment_snapshot": []any{map[string]any{"serial": "SN-123"}},
			},
		},
	}
	if _, err := db.InsertDiveRecord(ctx, user.ID, payload); err != nil {
		t.Fatalf("insert dive: %v", err)
	}
	if _, err := db.SaveEquipment(ctx, user.ID, []any{map[string]any{"id": "reg-1", "name": "Regulator", "serial": "EQ-SERIAL"}}); err != nil {
		t.Fatalf("save equipment: %v", err)
	}
	if _, err := db.SaveUserProfile(ctx, user.ID, map[string]any{
		"name": "Diver", "email": "private@example.test", "public_dives_enabled": true, "public_slug": "fields-diver",
		"licenses": []any{map[string]any{"id": "lic-1", "company": "PADI", "student_number": "STUDENT-42"}},
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}

	profile, dives, _, err := db.PublicProfile(ctx, "fields-diver", 500)
	if err != nil || profile == nil || len(dives) != 1 {
		t.Fatalf("public profile: profile=%v dives=%d err=%v", profile, len(dives), err)
	}
	body, _ := json.Marshal(map[string]any{"diver": profile, "dives": dives})
	for _, private := range []string{user.ID, "private@example.test", "STUDENT-42", "PADI", "uid-secret", "sha-secret", "fp-secret", "nested-secret", "future_internal_field", "SN-123", "EQ-SERIAL", "reg-1", "samples", "raw_data"} {
		if strings.Contains(string(body), private) {
			t.Fatalf("public profile contains %q: %s", private, body)
		}
	}
	if dives[0].Fields.Logbook.Buddy != "Kai" || dives[0].Product != "Perdix" {
		t.Fatalf("public dive lost what the page shows: %s", body)
	}

	// Turning sharing off ends public access at once.
	if _, err := db.SaveUserProfile(ctx, user.ID, map[string]any{"public_dives_enabled": false}); err != nil {
		t.Fatalf("disable sharing: %v", err)
	}
	if profile, _, _, err := db.PublicProfile(ctx, "fields-diver", 500); err != nil || profile != nil {
		t.Fatalf("revoked sharing still served: profile=%v err=%v", profile, err)
	}
}

func TestPublicProfileLimitsDivesButCountsAll(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_public_limit", "public-limit@example.test")
	for index := 0; index < 5; index++ {
		insertTestDive(t, ctx, db, user.ID, "dive-"+strconv.Itoa(index), "complete")
	}
	insertTestDive(t, ctx, db, user.ID, "waiting", "imported")
	enablePublicProfile(t, ctx, db, user.ID, "limit-diver")

	_, dives, total, err := db.PublicProfile(ctx, "limit-diver", 3)
	if err != nil {
		t.Fatalf("public profile: %v", err)
	}
	if len(dives) != 3 || total != 5 {
		t.Fatalf("got %d dives of %d, expected 3 of 5 committed dives", len(dives), total)
	}
}
