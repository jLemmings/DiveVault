package migrations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jlemmings/divevault/backend/internal/store"
)

// migratedTestDB creates an isolated schema, migrates it and returns a store.
// It is skipped unless TEST_DATABASE_URL points at a PostgreSQL server.
func migratedTestDB(t *testing.T) (*store.DB, context.Context) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)

	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open admin connection: %v", err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("divevault_auth_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })

	separator := "?"
	if strings.Contains(databaseURL, "?") {
		separator = "&"
	}
	db, err := store.OpenPool(ctx, databaseURL+separator+"search_path="+schema, 4)
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	t.Cleanup(db.Close)
	if _, err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db, ctx
}

func createTestUser(t *testing.T, ctx context.Context, db *store.DB, id string, email string) *store.AuthUser {
	t.Helper()
	user, err := db.CreateAuthUser(ctx, id, email, "scrypt$00$00", "", "", "user")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func TestMigrationV15KeepsLegacyOrphansAndIsRerunnable(t *testing.T) {
	db, ctx := migratedTestDB(t)
	pool := db.Pool()
	if _, err := pool.Exec(ctx, `ALTER TABLE dives DROP CONSTRAINT fk_dives_auth_user`); err != nil {
		t.Fatalf("drop constraint: %v", err)
	}
	if _, err := pool.Exec(ctx, `
        INSERT INTO dives(user_id, vendor, product, dive_uid, raw_sha256, raw_data, imported_at)
        VALUES ('legacy', 'v', 'p', 'uid-1', 'sha', '\x00', 'now')
    `); err != nil {
		t.Fatalf("insert legacy dive: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE app_schema_version SET version=14`); err != nil {
		t.Fatalf("reset version: %v", err)
	}
	version, err := Migrate(ctx, db)
	if err != nil || version != CurrentSchemaVersion {
		t.Fatalf("re-migrate: version=%d err=%v", version, err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM dives WHERE user_id='legacy'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy dive count=%d err=%v", count, err)
	}
	if _, err := pool.Exec(ctx, `
        INSERT INTO dives(user_id, vendor, product, dive_uid, raw_sha256, raw_data, imported_at)
        VALUES ('nobody', 'v', 'p', 'uid-2', 'sha', '\x00', 'now')
    `); err == nil {
		t.Fatalf("expected new orphaned dive to violate the foreign key")
	}
}

func TestDeletingUserCascadesToOwnedData(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_cascade", "cascade@example.test")
	inserted, err := db.InsertDiveRecord(ctx, user.ID, map[string]any{"vendor": "v", "product": "p", "dive_uid": "d1", "raw_sha256": "s", "raw_data_b64": "AA=="})
	if err != nil || !inserted {
		t.Fatalf("insert dive: inserted=%v err=%v", inserted, err)
	}
	if err := db.SaveDeviceState(ctx, user.ID, "v", "p", nil); err != nil {
		t.Fatalf("save device state: %v", err)
	}
	deleted, err := db.DeleteAuthUser(ctx, user.ID)
	if err != nil || !deleted {
		t.Fatalf("delete user: deleted=%v err=%v", deleted, err)
	}
	var dives, states int
	_ = db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM dives WHERE user_id=$1`, user.ID).Scan(&dives)
	_ = db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM device_state WHERE user_id=$1`, user.ID).Scan(&states)
	if dives != 0 || states != 0 {
		t.Fatalf("orphaned data remains: dives=%d device_states=%d", dives, states)
	}
}

func TestCLIAuthTokenIsReleasedOnceToPollTokenHolder(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_cli", "cli@example.test")
	now := time.Now().Unix()
	if _, err := db.CreateCLIAuthRequest(ctx, "code-1", "dvpoll_secret", "203.0.113.7", "DiveSync/2.0 (Windows)", 600, now); err != nil {
		t.Fatalf("create request: %v", err)
	}
	pending, err := db.GetCLIAuthRequestStatus(ctx, "code-1", "", true, "dvsync_unused", now)
	if err != nil || pending == nil || pending.RequesterIP != "203.0.113.7" || pending.RequesterUserAgent != "DiveSync/2.0 (Windows)" || pending.Token != nil {
		t.Fatalf("pending request details: %+v err=%v", pending, err)
	}
	claims := map[string]any{"sub": user.ID, "email": user.Email, "sid": "session_1"}
	approved, err := db.ApproveCLIAuthRequest(ctx, "code-1", claims, 1800, now)
	if err != nil || approved == nil || approved.Status != "approved" {
		t.Fatalf("approve: entry=%+v err=%v", approved, err)
	}
	var storedBeforeClaim int
	_ = db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM cli_sync_auth_requests WHERE token IS NOT NULL OR token_hash IS NOT NULL`).Scan(&storedBeforeClaim)
	if storedBeforeClaim != 0 {
		t.Fatalf("sync token material stored before it was claimed")
	}

	// Someone who only knows the code (e.g. from the approval URL).
	anonymous, err := db.GetCLIAuthRequestStatus(ctx, "code-1", "", true, "dvsync_attacker", now)
	if err != nil || anonymous == nil || anonymous.Token != nil || anonymous.Email != nil {
		t.Fatalf("anonymous poll leaked data: %+v err=%v", anonymous, err)
	}
	wrong, err := db.GetCLIAuthRequestStatus(ctx, "code-1", "dvpoll_wrong", false, "dvsync_attacker", now)
	if err != nil || wrong.Token != nil {
		t.Fatalf("wrong poll token received token: %+v err=%v", wrong, err)
	}
	first, err := db.GetCLIAuthRequestStatus(ctx, "code-1", "dvpoll_secret", true, "dvsync_token", now)
	if err != nil || first.Token == nil || *first.Token != "dvsync_token" {
		t.Fatalf("legitimate poll: %+v err=%v", first, err)
	}
	second, err := db.GetCLIAuthRequestStatus(ctx, "code-1", "dvpoll_secret", true, "dvsync_second", now)
	if err != nil || second.Token != nil {
		t.Fatalf("token released twice: %+v err=%v", second, err)
	}

	var storedPlaintext int
	_ = db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM cli_sync_auth_requests WHERE token IS NOT NULL OR token_hash = 'dvsync_token'`).Scan(&storedPlaintext)
	if storedPlaintext != 0 {
		t.Fatalf("sync token stored in plaintext after claim")
	}
	verified, err := db.VerifyCLIAuthToken(ctx, "dvsync_token", now)
	if err != nil || verified == nil || verified["sub"] != user.ID {
		t.Fatalf("verify token: %+v err=%v", verified, err)
	}
	if unclaimed, err := db.VerifyCLIAuthToken(ctx, "dvsync_second", now); err != nil || unclaimed != nil {
		t.Fatalf("unclaimed token verified: %+v err=%v", unclaimed, err)
	}
}

func TestRevokedSessionsAreRecordedAndCleanedUp(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_logout", "logout@example.test")
	now := time.Now().Unix()
	if err := db.RevokeSession(ctx, "session_a", user.ID, now+60); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := db.RevokeSession(ctx, "session_a", user.ID, now+60); err != nil {
		t.Fatalf("revoking twice must be idempotent: %v", err)
	}
	if revoked, err := db.IsSessionRevoked(ctx, "session_a"); err != nil || !revoked {
		t.Fatalf("session_a revoked=%v err=%v", revoked, err)
	}
	if revoked, err := db.IsSessionRevoked(ctx, "session_b"); err != nil || revoked {
		t.Fatalf("session_b revoked=%v err=%v", revoked, err)
	}
	if err := db.CleanupExpiredAuth(ctx, now+120); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if revoked, _ := db.IsSessionRevoked(ctx, "session_a"); revoked {
		t.Fatalf("expired revocation was not cleaned up")
	}
}

func TestUpgradePasswordHashKeepsSessions(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_rehash", "rehash@example.test")
	if err := db.UpgradeAuthUserPasswordHash(ctx, user.ID, "scrypt$00$00", "scrypt$ln=15,r=8,p=3$01$01"); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	upgraded, err := db.GetAuthUserByID(ctx, user.ID)
	if err != nil || upgraded.PasswordHash != "scrypt$ln=15,r=8,p=3$01$01" || upgraded.TokenVersion != user.TokenVersion {
		t.Fatalf("upgraded user: %+v err=%v", upgraded, err)
	}
	// A stale old hash (the password changed meanwhile) must not be applied.
	if err := db.UpgradeAuthUserPasswordHash(ctx, user.ID, "scrypt$00$00", "scrypt$ln=15,r=8,p=3$02$02"); err != nil {
		t.Fatalf("stale upgrade: %v", err)
	}
	if current, _ := db.GetAuthUserByID(ctx, user.ID); current.PasswordHash != "scrypt$ln=15,r=8,p=3$01$01" {
		t.Fatalf("stale upgrade overwrote hash: %s", current.PasswordHash)
	}
}

func TestDemoModeRefusesRealInstance(t *testing.T) {
	db, ctx := migratedTestDB(t)
	owner, err := db.CreateBootstrapAuthUser(ctx, "user_owner", "owner@example.test", "scrypt$00$00", "", "")
	if err != nil || owner == nil {
		t.Fatalf("bootstrap owner: %+v err=%v", owner, err)
	}
	if err := db.EnsureDemoAdmin(ctx); !errors.Is(err, store.ErrDemoModeOnRealInstance) {
		t.Fatalf("EnsureDemoAdmin on real instance err=%v", err)
	}
	settings, _ := db.GetAuthInstanceSettings(ctx)
	if settings.OwnerUserID != owner.ID {
		t.Fatalf("owner changed to %q", settings.OwnerUserID)
	}
}

func TestDemoModeKeepsWorkingOnDemoInstance(t *testing.T) {
	db, ctx := migratedTestDB(t)
	if err := db.EnsureDemoAdmin(ctx); err != nil {
		t.Fatalf("first demo start: %v", err)
	}
	// Visitors of a demo instance may create further accounts.
	createTestUser(t, ctx, db, "user_visitor", "visitor@example.test")
	if err := db.EnsureDemoAdmin(ctx); err != nil {
		t.Fatalf("restart of demo instance: %v", err)
	}
	settings, _ := db.GetAuthInstanceSettings(ctx)
	if settings.OwnerUserID != store.DemoAdminUserID {
		t.Fatalf("demo owner = %q", settings.OwnerUserID)
	}
}

func TestInviteTokensAreHashedAtRest(t *testing.T) {
	db, ctx := migratedTestDB(t)
	owner := createTestUser(t, ctx, db, "user_owner", "owner@example.test")
	now := time.Now().Unix()
	invite, err := db.CreateAuthInvite(ctx, store.Invite{Token: "invite-plain", Email: "new@example.test", Role: "user", InvitedByUserID: owner.ID, CreatedAt: now, ExpiresAt: now + 3600})
	if err != nil || invite.Token != "invite-plain" {
		t.Fatalf("create invite: %+v err=%v", invite, err)
	}
	var plaintextRows int
	_ = db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM auth_user_invites WHERE token='invite-plain'`).Scan(&plaintextRows)
	if plaintextRows != 0 {
		t.Fatalf("invite token stored in plaintext")
	}
	found, err := db.GetAuthInviteByToken(ctx, "invite-plain", now)
	if err != nil || found == nil || found.Email != "new@example.test" {
		t.Fatalf("lookup invite: %+v err=%v", found, err)
	}
	user, err := db.CreateAuthUserFromInvite(ctx, "invite-plain", "user_invited", "scrypt$00$00")
	if err != nil || user == nil || user.Email != "new@example.test" {
		t.Fatalf("accept invite: %+v err=%v", user, err)
	}
	if _, err := db.CreateAuthUserFromInvite(ctx, "invite-plain", "user_again", "scrypt$00$00"); err == nil || !store.IsValidationError(err) {
		t.Fatalf("expected reused invite to fail with validation error, got %v", err)
	}
}

func TestUpdateAuthUserBumpsTokenVersionOnSecurityChanges(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_tv", "tv@example.test")
	createTestUser(t, ctx, db, "user_other", "other@example.test")

	name := "Renamed"
	updated, err := db.UpdateAuthUser(ctx, user.ID, store.AuthUserPatch{FirstName: &name})
	if err != nil || updated.TokenVersion != user.TokenVersion {
		t.Fatalf("name change bumped token version: %+v err=%v", updated, err)
	}
	hash := "scrypt$11$11"
	updated, err = db.UpdateAuthUser(ctx, user.ID, store.AuthUserPatch{PasswordHash: &hash})
	if err != nil || updated.TokenVersion != user.TokenVersion+1 {
		t.Fatalf("password change did not bump token version: %+v err=%v", updated, err)
	}
	inactive := false
	updated, err = db.UpdateAuthUser(ctx, user.ID, store.AuthUserPatch{IsActive: &inactive})
	if err != nil || updated.TokenVersion != user.TokenVersion+2 || updated.IsActive {
		t.Fatalf("deactivation did not bump token version: %+v err=%v", updated, err)
	}
	taken := "other@example.test"
	if _, err := db.UpdateAuthUser(ctx, user.ID, store.AuthUserPatch{Email: &taken}); !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}
}

func TestBootstrapRegistrationCreatesExactlyOneOwner(t *testing.T) {
	db, ctx := migratedTestDB(t)
	var wg sync.WaitGroup
	results := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := db.CreateBootstrapAuthUser(ctx, fmt.Sprintf("user_boot_%d", i), fmt.Sprintf("boot%d@example.test", i), "scrypt$00$00", "", "")
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("bootstrap successes = %d, expected exactly 1", successes)
	}
	settings, err := db.GetAuthInstanceSettings(ctx)
	if err != nil || !settings.Initialized || settings.OwnerUserID == "" || settings.UserCount != 1 {
		t.Fatalf("unexpected settings after bootstrap: %+v err=%v", settings, err)
	}
}
