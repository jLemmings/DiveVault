package auth

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeBearerToken(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		" token ":             "token",
		"Bearer token":        "token",
		"bearer token":        "token",
		`"Bearer token"`:      "token",
		"'Bearer token'":      "token",
		"Bearer    spaced":    "spaced",
		"Bearer quoted token": "quoted token",
	}
	for input, expected := range cases {
		if actual := NormalizeBearerToken(input); actual != expected {
			t.Fatalf("NormalizeBearerToken(%q) = %q, expected %q", input, actual, expected)
		}
	}
}

func TestVerifyPasswordAcceptsScryptHash(t *testing.T) {
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	hash, err := hashPasswordWithSalt("password123", salt, currentScryptParams)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if !strings.HasPrefix(hash, "scrypt$ln=15,r=8,p=3$") {
		t.Fatalf("hash does not record its parameters: %s", hash)
	}
	if !VerifyPassword("password123", hash) {
		t.Fatalf("expected scrypt hash to verify")
	}
	if VerifyPassword("wrong", hash) {
		t.Fatalf("expected wrong password to fail")
	}
	if NeedsRehash(hash) {
		t.Fatalf("current hash should not need a rehash")
	}
}

func TestVerifyPasswordAcceptsLegacyHashAndFlagsRehash(t *testing.T) {
	// Pre-parameter format: scrypt$<salt>$<key>, implicitly N=2^14, r=8, p=1.
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	key, err := scryptKey("password123", salt, scryptParams{logN: 14, r: 8, p: 1}, 64)
	if err != nil {
		t.Fatalf("derive key: %v", err)
	}
	legacy := "scrypt$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(key)
	if !VerifyPassword("password123", legacy) {
		t.Fatalf("expected legacy hash to verify")
	}
	if VerifyPassword("wrong", legacy) {
		t.Fatalf("expected wrong password to fail against legacy hash")
	}
	if !NeedsRehash(legacy) {
		t.Fatalf("legacy hash must be flagged for rehash")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	for _, hash := range []string{
		"", "bcrypt$hash", "scrypt$badhex$digest", "scrypt$00", "scrypt$00$badhex",
		"scrypt$ln=15,r=8$00$00", "scrypt$ln=30,r=8,p=1$00$00", "scrypt$ln=15,r=8,p=1,x=1$00$00", "scrypt$a$b$c$d",
	} {
		if VerifyPassword("password123", hash) {
			t.Fatalf("expected malformed hash %q to fail", hash)
		}
		if NeedsRehash(hash) {
			t.Fatalf("malformed hash %q must not be flagged for rehash", hash)
		}
	}
}

func TestPasswordProblem(t *testing.T) {
	cases := map[string]bool{
		"short":                   false,
		"password123":             false,
		"Password123":             false,
		"diver@example.test":      false,
		"diver-example":           true,
		"correct horse battery":   true,
		strings.Repeat("a", 1025): false,
	}
	for password, acceptable := range cases {
		if got := PasswordProblem(password, "diver@example.test") == ""; got != acceptable {
			t.Fatalf("PasswordProblem(%q) acceptable=%v, expected %v", password, got, acceptable)
		}
	}
	if PasswordProblem("diverdiver", "diverdiver@example.test") == "" {
		t.Fatalf("password equal to the email local part must be rejected")
	}
}

func TestIssueAndVerifySessionToken(t *testing.T) {
	token, err := IssueSessionToken("user_1", "diver@example.test", "admin", 3, "secret", "issuer", "audience", 60)
	if err != nil {
		t.Fatalf("IssueSessionToken returned error: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	claims, err := (Verifier{Secret: "secret", Issuer: "issuer", Audience: "audience"}).VerifyRequest(context.Background(), request)
	if err != nil {
		t.Fatalf("VerifyRequest returned error: %v", err)
	}
	if PrincipalID(claims) != "user_1" {
		t.Fatalf("PrincipalID = %q", PrincipalID(claims))
	}
	if claims["email"] != "diver@example.test" || claims["role"] != "admin" || claims["token_type"] != "session_token" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if TokenVersion(claims) != 3 {
		t.Fatalf("TokenVersion = %d", TokenVersion(claims))
	}
}

func TestVerifyRequestRejectsWrongAudience(t *testing.T) {
	token, err := IssueSessionToken("user_1", "diver@example.test", "user", 0, "secret", "issuer", "audience", 300)
	if err != nil {
		t.Fatalf("IssueSessionToken returned error: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	_, err = (Verifier{Secret: "secret", Issuer: "issuer", Audience: "other"}).VerifyRequest(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "Invalid session token") {
		t.Fatalf("expected invalid session token error, got %v", err)
	}
}

func TestVerifyRequestIgnoresSessionCookie(t *testing.T) {
	token, err := IssueSessionToken("user_cookie", "cookie@example.test", "user", 0, "secret", "issuer", "audience", 300)
	if err != nil {
		t.Fatalf("IssueSessionToken returned error: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.AddCookie(&http.Cookie{Name: "__session", Value: token})

	if _, err := (Verifier{Secret: "secret", Issuer: "issuer", Audience: "audience"}).VerifyRequest(context.Background(), request); err == nil {
		t.Fatalf("expected cookie-only request to be rejected")
	}
}

func TestHashTokenIsStableAndHex(t *testing.T) {
	if HashToken("abc") != HashToken("abc") || len(HashToken("abc")) != 64 || HashToken("abc") == HashToken("abd") {
		t.Fatalf("unexpected token hash behaviour")
	}
}

func TestVerifyRequestUsesSyncVerifier(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/dives", nil)
	request.Header.Set("Authorization", "Bearer dvsync_token")
	verifier := Verifier{SyncTokenVerifier: syncTokenVerifierFunc(func(_ context.Context, token string) (Claims, error) {
		if token != "dvsync_token" {
			t.Fatalf("token = %q", token)
		}
		return Claims{"user_id": "sync-user", "token_type": "cli_sync"}, nil
	})}

	claims, err := verifier.VerifyRequest(context.Background(), request)
	if err != nil {
		t.Fatalf("VerifyRequest returned error: %v", err)
	}
	if PrincipalID(claims) != "sync-user" {
		t.Fatalf("PrincipalID = %q", PrincipalID(claims))
	}
}

func TestPrincipalIDFallbacks(t *testing.T) {
	for _, claims := range []Claims{{"sub": "sub-id"}, {"user_id": "user-id"}, {"subject": "subject-id"}} {
		if PrincipalID(claims) == "" {
			t.Fatalf("expected principal for %+v", claims)
		}
	}
}

type syncTokenVerifierFunc func(context.Context, string) (Claims, error)

func (f syncTokenVerifierFunc) VerifyToken(ctx context.Context, token string) (Claims, error) {
	return f(ctx, token)
}
