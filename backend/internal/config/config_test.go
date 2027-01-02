package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAppliesFlagsAndMinimumTokenTTL(t *testing.T) {
	cfg, err := Load([]string{
		"--host", "0.0.0.0",
		"--port", "9000",
		"--auth-token-ttl-seconds", "10",
		"--demo-mode", "enabled",
		"--trust-forwarded-headers", "true",
		"--request-timeout-seconds", "45",
		"--log-level", "debug",
		"--frontend-dir", ".",
	})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Addr() != "0.0.0.0:9000" {
		t.Fatalf("Addr = %q", cfg.Addr())
	}
	if cfg.AuthTokenTTLSeconds != 300 {
		t.Fatalf("AuthTokenTTLSeconds = %d, expected minimum 300", cfg.AuthTokenTTLSeconds)
	}
	if !cfg.DemoMode || !cfg.TrustForwardedHeaders {
		t.Fatalf("expected demo mode and trusted forwarded headers to be enabled")
	}
	if cfg.RequestTimeoutSeconds != 45 {
		t.Fatalf("RequestTimeoutSeconds = %d", cfg.RequestTimeoutSeconds)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("LogLevel = %v", cfg.LogLevel)
	}
	if !filepath.IsAbs(cfg.FrontendDir) {
		t.Fatalf("FrontendDir should resolve to an absolute path, got %q", cfg.FrontendDir)
	}
}

func TestLoadReadsEnvironmentDefaults(t *testing.T) {
	t.Setenv("HOST", "127.0.0.2")
	t.Setenv("PORT", "8123")
	t.Setenv("REQUEST_TIMEOUT_SECONDS", "12")
	t.Setenv("TRUST_FORWARDED_HEADERS", "yes")
	t.Setenv("METRICS_ENABLED", "enabled")

	cfg, err := Load([]string{"--frontend-dir", "."})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Host != "127.0.0.2" || cfg.Port != 8123 {
		t.Fatalf("host/port = %s/%d", cfg.Host, cfg.Port)
	}
	if cfg.RequestTimeoutSeconds != 12 || !cfg.TrustForwardedHeaders {
		t.Fatalf("timeout/trust forwarded = %d/%v", cfg.RequestTimeoutSeconds, cfg.TrustForwardedHeaders)
	}
	if cfg.Metrics != "enabled" {
		t.Fatalf("Metrics = %q", cfg.Metrics)
	}
}

func TestLoadDotEnvDoesNotOverrideExistingEnvironment(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("EXISTING=from-file\nNEW_VALUE='from file'\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Setenv("EXISTING", "from-env")
	t.Setenv("NEW_VALUE", "")

	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv returned error: %v", err)
	}
	if os.Getenv("EXISTING") != "from-env" {
		t.Fatalf("existing env was overwritten")
	}
	if os.Getenv("NEW_VALUE") != "from file" {
		t.Fatalf("NEW_VALUE = %q", os.Getenv("NEW_VALUE"))
	}
}

func TestParseHelpersFallbackOnInvalidInput(t *testing.T) {
	t.Setenv("BAD_INT", "nope")
	t.Setenv("BAD_FLOAT", "nope")
	if envInt("BAD_INT", 7) != 7 {
		t.Fatalf("envInt did not return fallback")
	}
	if envFloat("BAD_FLOAT", 2.5) != 2.5 {
		t.Fatalf("envFloat did not return fallback")
	}
	if parseBool("disabled") {
		t.Fatalf("disabled should parse false")
	}
	if parseLogLevel("warning") != slog.LevelWarn {
		t.Fatalf("warning should parse warn")
	}
}

func TestValidateForServeRejectsDefaultSecretOnPublicHost(t *testing.T) {
	cfg := Config{Host: "0.0.0.0", AuthJWTSecret: DefaultJWTSecret}
	if err := cfg.ValidateForServe(); err == nil {
		t.Fatalf("expected default secret to be rejected on 0.0.0.0")
	}
	cfg.AuthJWTSecret = "short"
	if err := cfg.ValidateForServe(); err == nil {
		t.Fatalf("expected short secret to be rejected on 0.0.0.0")
	}
	cfg.AuthJWTSecret = "0123456789abcdef0123456789abcdef"
	if err := cfg.ValidateForServe(); err != nil {
		t.Fatalf("expected strong secret to be accepted: %v", err)
	}
}

func TestValidateForServeAllowsDefaultSecretOnLoopback(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
		cfg := Config{Host: host, AuthJWTSecret: DefaultJWTSecret}
		if err := cfg.ValidateForServe(); err != nil {
			t.Fatalf("host %s: %v", host, err)
		}
	}
}

func TestUnquoteDotEnvValue(t *testing.T) {
	cases := map[string]string{
		`"quoted value"`:   "quoted value",
		`'single'`:         "single",
		`plain # comment`:  "plain",
		`"unbalanced`:      `"unbalanced`,
		`value"with"quote`: `value"with"quote`,
	}
	for input, expected := range cases {
		if got := unquoteDotEnvValue(input); got != expected {
			t.Fatalf("unquoteDotEnvValue(%q) = %q, expected %q", input, got, expected)
		}
	}
}

func TestBackupExpandedLimitDefaultsToFourTimesTheImportLimit(t *testing.T) {
	t.Setenv("MAX_BACKUP_EXPANDED_BYTES", "")
	cfg, err := Load([]string{"--frontend-dir", ".", "--max-backup-import-bytes", "1000"})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.MaxBackupExpandedBytes != 4000 {
		t.Fatalf("MaxBackupExpandedBytes = %d, expected 4000", cfg.MaxBackupExpandedBytes)
	}
	// A JSON backup is as large unpacked as uploaded, so the unpacked limit
	// never drops below the upload limit.
	cfg, err = Load([]string{"--frontend-dir", ".", "--max-backup-import-bytes", "1000", "--max-backup-expanded-bytes", "10"})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.MaxBackupExpandedBytes != 1000 {
		t.Fatalf("MaxBackupExpandedBytes = %d, expected the import limit 1000", cfg.MaxBackupExpandedBytes)
	}
}
