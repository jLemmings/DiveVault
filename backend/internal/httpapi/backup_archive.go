package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/jlemmings/divevault/backend/internal/store"
)

// backupSizes are the two sizes a restore checks: the upload itself and, for a
// ZIP, everything it unpacks to.
type backupSizes struct {
	CompressedBytes int64 `json:"compressed_bytes"`
	ExpandedBytes   int64 `json:"expanded_bytes"`
}

// backupLimits are the sizes this server restores.
type backupLimits struct {
	MaxImportBytes   int64 `json:"max_import_bytes"`
	MaxExpandedBytes int64 `json:"max_expanded_bytes"`
}

// restorable reports whether a backup of these sizes passes the import limits.
// Export and import both use it, so every backup this server says it can
// restore is one that the import accepts.
func (limits backupLimits) restorable(sizes backupSizes) bool {
	return sizes.CompressedBytes <= limits.MaxImportBytes && sizes.ExpandedBytes <= limits.MaxExpandedBytes
}

func zipExpandedBytes(reader *zip.Reader) int64 {
	total := int64(0)
	for _, file := range reader.File {
		total += int64(file.UncompressedSize64)
	}
	return total
}

func backupArchiveSizes(body []byte) (backupSizes, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return backupSizes{}, err
	}
	return backupSizes{CompressedBytes: int64(len(body)), ExpandedBytes: zipExpandedBytes(reader)}, nil
}

// readBackupZIPPayload unpacks a ZIP backup of at most maxBytes unpacked.
func readBackupZIPPayload(body []byte, maxBytes int64) (map[string]any, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	names := map[string]*zip.File{}
	total := zipExpandedBytes(reader)
	for _, file := range reader.File {
		if _, exists := names[file.Name]; exists {
			return nil, errors.New("Backup archive contains duplicate path " + strconv.Quote(file.Name))
		}
		if !safeBackupPath(file.Name) {
			return nil, errors.New("Backup archive contains unsafe path " + strconv.Quote(file.Name))
		}
		if file.Name != "backup.json" && file.Name != "divevault-backup.json" && !strings.HasPrefix(file.Name, "licenses/") {
			return nil, errors.New("Backup archive contains unexpected path " + strconv.Quote(file.Name))
		}
		names[file.Name] = file
	}
	if total > maxBytes {
		return nil, errors.New("Backup archive unpacks to more than this server restores (" + strconv.FormatInt(total, 10) + " of " + strconv.FormatInt(maxBytes, 10) + " bytes)")
	}
	manifestName := "backup.json"
	if names[manifestName] == nil {
		manifestName = "divevault-backup.json"
	}
	manifestFile := names[manifestName]
	if manifestFile == nil {
		return nil, errors.New("Backup archive is missing backup.json")
	}
	manifestBytes, err := readBackupZipMember(manifestFile, maxBytes, "Backup archive backup.json exceeds size limit")
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(manifestBytes, &payload); err != nil {
		return nil, errors.New("Backup archive backup.json is invalid JSON")
	}
	documents, _ := payload["license_documents"].([]any)
	remainingBytes := maxBytes - int64(len(manifestBytes))
	for index, document := range documents {
		item := mapValue(document)
		if stringAny(item["data_b64"]) != "" {
			continue
		}
		filePath := stringAny(item["file_path"])
		file := names[filePath]
		if filePath == "" || file == nil || !safeBackupPath(filePath) {
			return nil, errors.New("Backup license document " + strconv.Itoa(index+1) + " references a missing file")
		}
		data, err := readBackupZipMember(file, remainingBytes, "Backup archive exceeds size limit")
		if err != nil {
			return nil, err
		}
		remainingBytes -= int64(len(data))
		item["data_b64"] = base64.StdEncoding.EncodeToString(data)
		documents[index] = item
	}
	payload["license_documents"] = documents
	return payload, nil
}

func readBackupZipMember(file *zip.File, maxBytes int64, sizeError string) ([]byte, error) {
	if maxBytes < 0 {
		return nil, errors.New(sizeError)
	}
	rc, err := file.Open()
	if err != nil {
		return nil, errors.New("Backup archive contains unreadable file")
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, errors.New("Backup archive contains unreadable file")
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New(sizeError)
	}
	return data, nil
}

func validateBackupPayload(payload map[string]any) error {
	if _, ok := payload["profile"].(map[string]any); payload["profile"] != nil && !ok {
		return errors.New("Backup profile must be an object")
	}
	for _, field := range []string{"equipment", "device_states", "dives", "license_documents"} {
		if _, ok := payload[field].([]any); payload[field] != nil && !ok {
			return errors.New("Backup " + field + " must be an array")
		}
	}
	for index, state := range sliceValue(payload["device_states"]) {
		item := mapValue(state)
		if stringAny(item["vendor"]) == "" || stringAny(item["product"]) == "" {
			return errors.New("Backup device state " + strconv.Itoa(index+1) + " is missing vendor or product")
		}
	}
	for index, dive := range sliceValue(payload["dives"]) {
		item := mapValue(dive)
		missing := []string{}
		for _, key := range []string{"vendor", "product", "dive_uid", "raw_sha256", "raw_data_b64"} {
			if stringAny(item[key]) == "" {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			return errors.New("Backup dive " + strconv.Itoa(index+1) + " is missing required fields: " + strings.Join(missing, ", "))
		}
	}
	for index, document := range sliceValue(payload["license_documents"]) {
		item := mapValue(document)
		if stringAny(item["license_id"]) == "" {
			return errors.New("Backup license document " + strconv.Itoa(index+1) + " is missing license_id")
		}
		if stringAny(item["data_b64"]) == "" {
			return errors.New("Backup license document " + strconv.Itoa(index+1) + " is missing data_b64")
		}
	}
	return nil
}

// backupFromPayload turns a validated backup.json into what the store
// restores. Card PDFs are decoded here, so a bad file rejects the backup
// before anything is written.
func backupFromPayload(payload map[string]any) (store.Backup, error) {
	backup := store.Backup{}
	if profile, ok := payload["profile"].(map[string]any); ok && len(profile) > 0 {
		backup.Profile = profile
	}
	if equipment, ok := payload["equipment"].([]any); ok {
		backup.Equipment = make([]map[string]any, 0, len(equipment))
		for index, entry := range equipment {
			item, ok := entry.(map[string]any)
			if !ok {
				return store.Backup{}, errors.New("Backup equipment " + strconv.Itoa(index+1) + " must be an object")
			}
			backup.Equipment = append(backup.Equipment, item)
		}
	}
	for _, state := range sliceValue(payload["device_states"]) {
		item := mapValue(state)
		backup.DeviceStates = append(backup.DeviceStates, store.BackupDeviceState{
			Vendor:         stringAny(item["vendor"]),
			Product:        stringAny(item["product"]),
			FingerprintHex: nullableStringAny(item["fingerprint_hex"]),
		})
	}
	for index, dive := range sliceValue(payload["dives"]) {
		item, ok := dive.(map[string]any)
		if !ok {
			return store.Backup{}, errors.New("Backup dive " + strconv.Itoa(index+1) + " must be a JSON object")
		}
		backup.Dives = append(backup.Dives, item)
	}
	for _, document := range sliceValue(payload["license_documents"]) {
		item := mapValue(document)
		filename, contentType, data, err := decodePDFPayload(stringAny(item["filename"]), defaultString(stringAny(item["content_type"]), "application/pdf"), stringAny(item["data_b64"]))
		if err != nil {
			return store.Backup{}, err
		}
		backup.LicenseDocuments = append(backup.LicenseDocuments, store.BackupLicenseDocument{
			LicenseID: stringAny(item["license_id"]), Filename: filename, ContentType: contentType, Data: data,
		})
	}
	return backup, nil
}
