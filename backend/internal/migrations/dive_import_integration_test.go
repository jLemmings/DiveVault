package migrations

import (
	"testing"

	"github.com/jlemmings/divevault/backend/internal/importers"
)

// Issue #224: CSV imports were saved with NULL duration and depth columns, and
// Subsurface imports with a NULL avg_depth_m.

func TestCSVImportStoresDurationAndDepthColumns(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_csv_import", "csv-import@example.test")
	payloads, _, err := importers.CSVPayloads("dive_uid,started_at,duration_seconds,max_depth_m,avg_depth_m,site\ntest-001,2026-01-01T10:00:00Z,2100,25,12.5,Test Reef\n")
	if err != nil {
		t.Fatalf("CSVPayloads returned error: %v", err)
	}
	inserted, err := db.InsertDiveRecord(ctx, user.ID, payloads[0])
	if err != nil || !inserted {
		t.Fatalf("insert dive: inserted=%v err=%v", inserted, err)
	}
	dives, _, err := db.ListDives(ctx, user.ID, false, false, 10, 0)
	if err != nil || len(dives) != 1 {
		t.Fatalf("list dives: count=%d err=%v", len(dives), err)
	}
	dive := dives[0]
	if dive.DurationSeconds == nil || *dive.DurationSeconds != 2100 {
		t.Fatalf("duration_seconds = %v, expected 2100", dive.DurationSeconds)
	}
	if dive.MaxDepthM == nil || *dive.MaxDepthM != 25 {
		t.Fatalf("max_depth_m = %v, expected 25", dive.MaxDepthM)
	}
	if dive.AvgDepthM == nil || *dive.AvgDepthM != 12.5 {
		t.Fatalf("avg_depth_m = %v, expected 12.5", dive.AvgDepthM)
	}
}

func TestMigrationV17BackfillsCSVImportColumns(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_csv_backfill", "csv-backfill@example.test")
	pool := db.Pool()
	// Rows as the broken importer saved them: values only in import_payload_json.
	if _, err := pool.Exec(ctx, `
        INSERT INTO dives(user_id, vendor, product, dive_uid, raw_sha256, raw_data, imported_at, import_payload_json)
        VALUES
            ($1, 'CSV', 'Import', 'csv-broken', 'sha1', '\x00', 'now',
             '{"duration_seconds": 2100, "max_depth_m": 25, "avg_depth_m": null, "fields": {"source": "csv"}}'),
            ($1, 'Shearwater', 'Perdix', 'not-csv', 'sha2', '\x00', 'now',
             '{"duration_seconds": 1800, "max_depth_m": 20, "fields": {}}')
    `, user.ID); err != nil {
		t.Fatalf("insert dives: %v", err)
	}
	// Subsurface imports saved duration and max depth but lost avg_depth_m.
	if _, err := pool.Exec(ctx, `
        INSERT INTO dives(user_id, vendor, product, dive_uid, raw_sha256, raw_data, imported_at, duration_seconds, max_depth_m, import_payload_json)
        VALUES ($1, 'Subsurface', 'Perdix', 'subsurface-broken', 'sha4', '\x00', 'now', 2520, 30,
                '{"duration_seconds": 2520, "max_depth_m": 30, "avg_depth_m": 12, "fields": {"source": "subsurface"}}')
    `, user.ID); err != nil {
		t.Fatalf("insert Subsurface dive: %v", err)
	}
	// A CSV dive that already has duration_ms must keep duration_seconds NULL.
	if _, err := pool.Exec(ctx, `
        INSERT INTO dives(user_id, vendor, product, dive_uid, raw_sha256, raw_data, imported_at, duration_ms, import_payload_json)
        VALUES ($1, 'CSV', 'Import', 'csv-with-ms', 'sha3', '\x00', 'now', 600000,
                '{"duration_seconds": 2100, "max_depth_m": 18, "fields": {"source": "csv"}}')
    `, user.ID); err != nil {
		t.Fatalf("insert dive with duration_ms: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE app_schema_version SET version=16`); err != nil {
		t.Fatalf("reset version: %v", err)
	}
	version, err := Migrate(ctx, db)
	if err != nil || version != CurrentSchemaVersion {
		t.Fatalf("re-migrate: version=%d err=%v", version, err)
	}

	type columns struct {
		durationSeconds *int64
		maxDepth        *float64
		avgDepth        *float64
	}
	read := func(diveUID string) columns {
		t.Helper()
		var c columns
		if err := pool.QueryRow(ctx, `SELECT duration_seconds, max_depth_m, avg_depth_m FROM dives WHERE dive_uid=$1`, diveUID).Scan(&c.durationSeconds, &c.maxDepth, &c.avgDepth); err != nil {
			t.Fatalf("read %s: %v", diveUID, err)
		}
		return c
	}

	broken := read("csv-broken")
	if broken.durationSeconds == nil || *broken.durationSeconds != 2100 {
		t.Fatalf("csv-broken duration_seconds = %v, expected 2100", broken.durationSeconds)
	}
	if broken.maxDepth == nil || *broken.maxDepth != 25 {
		t.Fatalf("csv-broken max_depth_m = %v, expected 25", broken.maxDepth)
	}
	if broken.avgDepth != nil {
		t.Fatalf("csv-broken avg_depth_m = %v, expected NULL for a null payload value", *broken.avgDepth)
	}

	other := read("not-csv")
	if other.durationSeconds != nil || other.maxDepth != nil {
		t.Fatalf("non-CSV dive was changed: duration=%v depth=%v", other.durationSeconds, other.maxDepth)
	}

	subsurface := read("subsurface-broken")
	if subsurface.avgDepth == nil || *subsurface.avgDepth != 12 {
		t.Fatalf("subsurface-broken avg_depth_m = %v, expected 12", subsurface.avgDepth)
	}

	withMS := read("csv-with-ms")
	if withMS.durationSeconds != nil {
		t.Fatalf("csv-with-ms duration_seconds = %d, expected NULL because duration_ms is set", *withMS.durationSeconds)
	}
	if withMS.maxDepth == nil || *withMS.maxDepth != 18 {
		t.Fatalf("csv-with-ms max_depth_m = %v, expected 18", withMS.maxDepth)
	}
}
