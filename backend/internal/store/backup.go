package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

// RestoreMode says what a backup restore does with data the account already has.
type RestoreMode string

const (
	// RestorePreview reports what a merge or replace would do and writes nothing.
	RestorePreview RestoreMode = "preview"
	// RestoreMerge adds what the account is missing and keeps everything it has.
	RestoreMerge RestoreMode = "merge"
	// RestoreReplace makes the account match the backup: data that is not in
	// the backup is removed.
	RestoreReplace RestoreMode = "replace"
)

// ParseRestoreMode reads a mode name. An empty name is a merge, the mode that
// never removes data.
func ParseRestoreMode(value string) (RestoreMode, bool) {
	switch RestoreMode(strings.ToLower(strings.TrimSpace(value))) {
	case "", RestoreMerge:
		return RestoreMerge, true
	case RestoreReplace:
		return RestoreReplace, true
	case RestorePreview:
		return RestorePreview, true
	}
	return "", false
}

// Backup is a validated backup archive, ready to restore.
type Backup struct {
	// Profile is nil when the backup has no profile.
	Profile map[string]any
	// Equipment is nil when the backup has no equipment list.
	Equipment        []map[string]any
	DeviceStates     []BackupDeviceState
	Dives            []map[string]any
	LicenseDocuments []BackupLicenseDocument
}

type BackupDeviceState struct {
	Vendor         string
	Product        string
	FingerprintHex *string
}

type BackupLicenseDocument struct {
	LicenseID   string
	Filename    string
	ContentType string
	Data        []byte
}

// RestoreSummary counts what a restore changed, or for a preview what it would
// change.
type RestoreSummary struct {
	Mode   RestoreMode `json:"mode"`
	DryRun bool        `json:"dry_run"`
	// Replace is what a replace would do; only a preview reports it.
	Replace *RestoreSummary `json:"replace,omitempty"`

	DivesInBackup int `json:"dives_in_backup"`
	DivesInserted int `json:"dives_inserted"`
	// DivesExisting are backup dives the account already has. A merge keeps
	// them as they are; a replace restores them from the backup.
	DivesExisting int `json:"dives_existing"`
	// DivesConflicting are existing dives whose recorded data differs from the
	// backup's copy of the same dive.
	DivesConflicting int `json:"dives_conflicting"`
	// DivesRemoved are dives a replace deleted because the backup lacks them.
	DivesRemoved int `json:"dives_removed"`

	EquipmentImported int `json:"equipment_imported"`
	EquipmentRemoved  int `json:"equipment_removed"`

	ProfileEntriesImported int `json:"profile_entries_imported"`
	ProfileEntriesRemoved  int `json:"profile_entries_removed"`

	DeviceStatesImported     int `json:"device_states_imported"`
	LicenseDocumentsImported int `json:"license_documents_imported"`
}

// errPreviewRollback ends a preview's transaction so nothing it did is kept.
var errPreviewRollback = errors.New("restore preview rolled back")

// RestoreBackup restores backup into the account in one transaction: if any
// step fails, the account is left exactly as it was. A preview runs the merge
// and the replace in transactions that are always rolled back, so the counts
// it reports are what those modes would really do.
func (db *DB) RestoreBackup(ctx context.Context, userID string, backup Backup, mode RestoreMode) (RestoreSummary, error) {
	if mode == RestorePreview {
		merge, err := db.dryRunRestore(ctx, userID, backup, RestoreMerge)
		if err != nil {
			return RestoreSummary{}, err
		}
		replace, err := db.dryRunRestore(ctx, userID, backup, RestoreReplace)
		if err != nil {
			return RestoreSummary{}, err
		}
		merge.Mode = RestorePreview
		merge.DryRun = true
		replace.DryRun = true
		merge.Replace = &replace
		return merge, nil
	}
	if mode != RestoreMerge && mode != RestoreReplace {
		return RestoreSummary{}, ValidationError{Message: "Unknown restore mode"}
	}
	var summary RestoreSummary
	err := db.InTx(ctx, func(tx *DB) error {
		var err error
		summary, err = tx.restoreBackup(ctx, userID, backup, mode)
		return err
	})
	return summary, err
}

func (db *DB) dryRunRestore(ctx context.Context, userID string, backup Backup, mode RestoreMode) (RestoreSummary, error) {
	var summary RestoreSummary
	err := db.InTx(ctx, func(tx *DB) error {
		var err error
		summary, err = tx.restoreBackup(ctx, userID, backup, mode)
		if err != nil {
			return err
		}
		return errPreviewRollback
	})
	if errors.Is(err, errPreviewRollback) {
		err = nil
	}
	return summary, err
}

// restoreBackup does the work of RestoreBackup. It must run inside InTx.
func (db *DB) restoreBackup(ctx context.Context, userID string, backup Backup, mode RestoreMode) (RestoreSummary, error) {
	summary := RestoreSummary{Mode: mode, DivesInBackup: len(backup.Dives)}
	if err := db.restoreProfile(ctx, userID, backup.Profile, mode, &summary); err != nil {
		return summary, err
	}
	if err := db.restoreEquipment(ctx, userID, backup.Equipment, mode, &summary); err != nil {
		return summary, err
	}
	if err := db.restoreDeviceStates(ctx, userID, backup.DeviceStates, mode, &summary); err != nil {
		return summary, err
	}
	if err := db.restoreDives(ctx, userID, backup.Dives, mode, &summary); err != nil {
		return summary, err
	}
	if err := db.restoreLicenseDocuments(ctx, userID, backup.LicenseDocuments, mode, &summary); err != nil {
		return summary, err
	}
	return summary, nil
}

var profileCollections = []struct{ key, idColumn string }{
	{"licenses", "license_id"},
	{"dive_sites", "site_id"},
	{"buddies", "buddy_id"},
	{"guides", "guide_id"},
}

var profileTextFields = []string{"name", "email", "public_slug"}

func (db *DB) restoreProfile(ctx context.Context, userID string, profile map[string]any, mode RestoreMode, summary *RestoreSummary) error {
	if profile == nil && mode == RestoreMerge {
		return nil
	}
	existing, err := db.GetUserProfile(ctx, userID)
	if err != nil {
		return err
	}
	var hasProfile bool
	if err := db.conn().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM user_profile WHERE user_id=$1)", cleanText(userID)).Scan(&hasProfile); err != nil {
		return err
	}
	payload := map[string]any{}
	// An account that has never saved a profile has nothing to keep, so a
	// merge takes the backup's profile as it is.
	if mode == RestoreReplace || !hasProfile {
		for key, value := range profile {
			payload[key] = value
		}
		// The backup's lists replace the account's, so a list the backup does
		// not have is emptied.
		for _, collection := range profileCollections {
			next := sliceValue(profile[collection.key])
			payload[collection.key] = next
			summary.ProfileEntriesImported += len(next)
			summary.ProfileEntriesRemoved += len(sliceValue(existing[collection.key]))
		}
	} else {
		// Existing values win; the backup only fills what is still empty.
		for _, key := range profileTextFields {
			if stringValue(existing[key]) == "" && stringValue(profile[key]) != "" {
				payload[key] = profile[key]
			}
		}
		for _, collection := range profileCollections {
			current := sliceValue(existing[collection.key])
			added := missingProfileEntries(current, sliceValue(profile[collection.key]), collection.idColumn)
			if len(added) == 0 {
				continue
			}
			payload[collection.key] = append(append([]any{}, current...), added...)
			summary.ProfileEntriesImported += len(added)
		}
		if len(payload) == 0 {
			return nil
		}
	}
	_, err = db.SaveUserProfile(ctx, userID, payload)
	return err
}

// missingProfileEntries returns the backup entries the account does not have,
// matched by id and, for named entries such as buddies, by name.
func missingProfileEntries(current []any, backup []any, idColumn string) []any {
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, entry := range current {
		item := mapValue(entry)
		if id := stringValue(valueOr(item["id"], item[idColumn])); id != "" {
			ids[id] = true
		}
		if name := strings.ToLower(stringValue(item["name"])); name != "" {
			names[name] = true
		}
	}
	added := []any{}
	for _, entry := range backup {
		item := mapValue(entry)
		id := stringValue(valueOr(item["id"], item[idColumn]))
		name := strings.ToLower(stringValue(item["name"]))
		if (id != "" && ids[id]) || (name != "" && names[name]) {
			continue
		}
		if id != "" {
			ids[id] = true
		}
		if name != "" {
			names[name] = true
		}
		added = append(added, item)
	}
	return added
}

func (db *DB) restoreEquipment(ctx context.Context, userID string, equipment []map[string]any, mode RestoreMode, summary *RestoreSummary) error {
	if mode == RestoreReplace {
		tag, err := db.conn().Exec(ctx, "DELETE FROM user_equipment WHERE user_id=$1", cleanText(userID))
		if err != nil {
			return err
		}
		summary.EquipmentRemoved = int(tag.RowsAffected())
	}
	if len(equipment) == 0 {
		return nil
	}
	existing := map[string]bool{}
	if mode == RestoreMerge {
		items, err := db.ListEquipment(ctx, userID)
		if err != nil {
			return err
		}
		for _, item := range items {
			existing[equipmentID(item)] = true
		}
	}
	for _, item := range equipment {
		id := equipmentID(item)
		if id != "" && existing[id] {
			continue
		}
		if err := insertEquipment(ctx, db.conn(), userID, item); err != nil {
			return err
		}
		if id != "" {
			existing[id] = true
		}
		summary.EquipmentImported++
	}
	return nil
}

func (db *DB) restoreDeviceStates(ctx context.Context, userID string, states []BackupDeviceState, mode RestoreMode, summary *RestoreSummary) error {
	if mode == RestoreReplace {
		if _, err := db.conn().Exec(ctx, "DELETE FROM device_state WHERE user_id=$1", cleanText(userID)); err != nil {
			return err
		}
	}
	for _, state := range states {
		// A merge keeps the account's own sync position for a computer.
		tag, err := db.conn().Exec(ctx, `
            INSERT INTO device_state(user_id, vendor, product, fingerprint_hex, updated_at)
            VALUES ($1, $2, $3, $4, $5)
            ON CONFLICT (user_id, vendor, product) DO NOTHING
        `, cleanText(userID), cleanText(state.Vendor), cleanText(state.Product), state.FingerprintHex, nowISO())
		if err != nil {
			return err
		}
		summary.DeviceStatesImported += int(tag.RowsAffected())
	}
	return nil
}

func (db *DB) restoreDives(ctx context.Context, userID string, dives []map[string]any, mode RestoreMode, summary *RestoreSummary) error {
	// The account's dives by dive_uid, with the hash of their recorded data.
	existing := map[string]string{}
	rows, err := db.conn().Query(ctx, "SELECT dive_uid, raw_sha256 FROM dives WHERE user_id=$1", cleanText(userID))
	if err != nil {
		return err
	}
	for rows.Next() {
		var uid, sha string
		if err := rows.Scan(&uid, &sha); err != nil {
			rows.Close()
			return err
		}
		existing[uid] = sha
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	inBackup := map[string]bool{}
	for _, dive := range dives {
		uid := stringValue(dive["dive_uid"])
		if inBackup[uid] {
			continue
		}
		inBackup[uid] = true
		if sha, ok := existing[uid]; ok {
			summary.DivesExisting++
			if sha != stringValue(dive["raw_sha256"]) {
				summary.DivesConflicting++
			}
		}
	}
	if mode == RestoreReplace {
		for uid := range existing {
			if !inBackup[uid] {
				summary.DivesRemoved++
			}
		}
		if _, err := db.conn().Exec(ctx, "DELETE FROM dives WHERE user_id=$1", cleanText(userID)); err != nil {
			return err
		}
	}
	for _, dive := range dives {
		// Backups written by DiveVault hold each dive's import payload; older
		// or hand-made ones may not, and then the record itself is used.
		importPayload, _ := dive["import_payload"].(map[string]any)
		inserted, err := db.insertDive(ctx, userID, dive, importPayload)
		if err != nil {
			return err
		}
		if inserted {
			summary.DivesInserted++
		}
	}
	if mode == RestoreReplace {
		// Dives that were deleted and put back are restorations, not additions.
		summary.DivesInserted -= summary.DivesExisting
	}
	return nil
}

func (db *DB) restoreLicenseDocuments(ctx context.Context, userID string, documents []BackupLicenseDocument, mode RestoreMode, summary *RestoreSummary) error {
	if mode == RestoreReplace {
		if _, err := db.conn().Exec(ctx, "DELETE FROM user_profile_license_documents WHERE user_id=$1", cleanText(userID)); err != nil {
			return err
		}
	}
	for _, document := range documents {
		var exists int
		err := db.conn().QueryRow(ctx, "SELECT 1 FROM user_profile_licenses WHERE user_id=$1 AND license_id=$2", cleanText(userID), cleanText(document.LicenseID)).Scan(&exists)
		if err != nil {
			if isNoRows(err) {
				return ValidationError{Message: "License " + document.LicenseID + " does not exist in the imported profile"}
			}
			return err
		}
		// A merge keeps a card PDF the account already has.
		tag, err := db.conn().Exec(ctx, `
            INSERT INTO user_profile_license_documents(user_id, license_id, filename, content_type, pdf_data, uploaded_at)
            VALUES ($1, $2, $3, $4, $5, $6)
            ON CONFLICT (user_id, license_id) DO NOTHING
        `, cleanText(userID), cleanText(document.LicenseID), cleanText(document.Filename), cleanText(document.ContentType), document.Data, nowISO())
		if err != nil {
			return err
		}
		summary.LicenseDocumentsImported += int(tag.RowsAffected())
	}
	return nil
}
