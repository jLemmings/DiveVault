package migrations

import (
	"context"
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

	profile, dives, err := db.PublicProfile(ctx, "public-diver")
	if err != nil || profile == nil {
		t.Fatalf("public profile: profile=%v err=%v", profile, err)
	}
	if len(dives) != 1 {
		t.Fatalf("public dives = %d, expected only the committed dive", len(dives))
	}
	if status := dives[0].Fields["logbook"].(map[string]any)["status"]; status != "complete" {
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

	profile, _, err := db.PublicProfile(ctx, "deactivated-diver")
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
