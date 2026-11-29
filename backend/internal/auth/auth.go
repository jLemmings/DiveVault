package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/scrypt"
)

type Claims map[string]any

type Error struct {
	Status  int
	Message string
}

func (e Error) Error() string {
	return e.Message
}

type SyncTokenVerifier interface {
	VerifyToken(context.Context, string) (Claims, error)
}

type Verifier struct {
	Secret            string
	Issuer            string
	Audience          string
	SyncTokenVerifier SyncTokenVerifier
}

func NormalizeBearerToken(value string) string {
	normalized := strings.TrimSpace(value)
	if len(normalized) >= 2 {
		first := normalized[0]
		last := normalized[len(normalized)-1]
		if first == last && (first == '"' || first == '\'') {
			normalized = strings.TrimSpace(normalized[1 : len(normalized)-1])
		}
	}
	if strings.HasPrefix(strings.ToLower(normalized), "bearer ") {
		normalized = strings.TrimSpace(normalized[7:])
	}
	return normalized
}

func (v Verifier) VerifyRequest(ctx context.Context, r *http.Request) (Claims, error) {
	token := NormalizeBearerToken(extractToken(r))
	if token == "" {
		return nil, Error{Status: http.StatusUnauthorized, Message: "Missing authentication bearer token"}
	}
	if strings.HasPrefix(token, "dvsync_") {
		if v.SyncTokenVerifier == nil {
			return nil, Error{Status: http.StatusServiceUnavailable, Message: "Desktop sync login is not configured on the backend"}
		}
		claims, err := v.SyncTokenVerifier.VerifyToken(ctx, token)
		if err != nil || claims == nil {
			return nil, Error{Status: http.StatusUnauthorized, Message: "Desktop sync token is invalid or expired"}
		}
		return claims, nil
	}
	return v.verifySessionToken(token)
}

func (v Verifier) verifySessionToken(tokenString string) (Claims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %s", token.Header["alg"])
		}
		return []byte(v.Secret), nil
	}, jwt.WithIssuer(v.Issuer), jwt.WithAudience(v.Audience), jwt.WithLeeway(5*time.Second))
	if err != nil || !token.Valid {
		return nil, Error{Status: http.StatusUnauthorized, Message: "Invalid session token"}
	}
	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, Error{Status: http.StatusUnauthorized, Message: "Invalid session token: invalid claims"}
	}
	claims := Claims{}
	for key, value := range mapClaims {
		claims[key] = value
	}
	if _, ok := claims["token_type"]; !ok {
		claims["token_type"] = "session_token"
	}
	return claims, nil
}

// extractToken only accepts the Authorization header. Cookie-based auth is
// intentionally not supported: it would make state-changing endpoints
// CSRF-able without additional protection.
func extractToken(r *http.Request) string {
	authorization := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(authorization), "bearer ") {
		return strings.TrimSpace(authorization[7:])
	}
	return ""
}

func PrincipalID(claims Claims) string {
	for _, key := range []string{"sub", "user_id", "subject"} {
		if value, ok := claims[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

// TokenVersion returns the "tv" claim of a session token (0 when absent).
func TokenVersion(claims Claims) int {
	switch value := claims["tv"].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case int64:
		return int(value)
	default:
		return 0
	}
}

// Password hashes are stored as "scrypt$ln=<log2 N>,r=<r>,p=<p>$<salt>$<key>"
// so the cost can be raised later. Hashes in the original
// "scrypt$<salt>$<key>" format used N=2^14, r=8, p=1 and are upgraded on the
// next successful login (see NeedsRehash).
//
// The current parameters (N=2^15, r=8, p=3) are one of the OWASP-recommended
// scrypt configurations. They cost as much CPU as N=2^17, p=1 but need only
// 32 MiB of memory per hash instead of 128 MiB.
const (
	scryptLogN    = 15
	scryptR       = 8
	scryptP       = 3
	scryptKeyLen  = 64
	scryptSaltLen = 16

	legacyScryptLogN = 14
	legacyScryptR    = 8
	legacyScryptP    = 1
)

// maxConcurrentHashes bounds the memory scrypt can claim at once
// (32 MiB per hash), so a burst of logins cannot exhaust the process memory.
const maxConcurrentHashes = 4

var hashSlots = make(chan struct{}, maxConcurrentHashes)

type scryptParams struct {
	logN int
	r    int
	p    int
}

var currentScryptParams = scryptParams{logN: scryptLogN, r: scryptR, p: scryptP}

func HashPassword(password string) (string, error) {
	salt := make([]byte, scryptSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return hashPasswordWithSalt(password, salt, currentScryptParams)
}

func VerifyPassword(password string, passwordHash string) bool {
	params, salt, expected, ok := parsePasswordHash(passwordHash)
	if !ok {
		return false
	}
	actual, err := scryptKey(password, salt, params, len(expected))
	if err != nil {
		return false
	}
	return hmac.Equal(actual, expected)
}

// NeedsRehash reports whether a stored hash uses weaker parameters than the
// current ones and should be replaced after a successful login.
func NeedsRehash(passwordHash string) bool {
	params, _, _, ok := parsePasswordHash(passwordHash)
	return ok && params != currentScryptParams
}

func parsePasswordHash(passwordHash string) (scryptParams, []byte, []byte, bool) {
	parts := strings.Split(passwordHash, "$")
	if len(parts) < 3 || parts[0] != "scrypt" {
		return scryptParams{}, nil, nil, false
	}
	params := scryptParams{logN: legacyScryptLogN, r: legacyScryptR, p: legacyScryptP}
	encoded := parts[1:]
	switch len(parts) {
	case 3:
	case 4:
		parsed, ok := parseScryptParams(parts[1])
		if !ok {
			return scryptParams{}, nil, nil, false
		}
		params = parsed
		encoded = parts[2:]
	default:
		return scryptParams{}, nil, nil, false
	}
	salt, err := hex.DecodeString(encoded[0])
	if err != nil {
		return scryptParams{}, nil, nil, false
	}
	key, err := hex.DecodeString(encoded[1])
	if err != nil || len(key) == 0 {
		return scryptParams{}, nil, nil, false
	}
	return params, salt, key, true
}

func parseScryptParams(value string) (scryptParams, bool) {
	params := scryptParams{}
	seen := 0
	for _, field := range strings.Split(value, ",") {
		name, raw, ok := strings.Cut(field, "=")
		if !ok {
			return scryptParams{}, false
		}
		number, err := strconv.Atoi(raw)
		if err != nil || number < 1 {
			return scryptParams{}, false
		}
		switch name {
		case "ln":
			params.logN = number
		case "r":
			params.r = number
		case "p":
			params.p = number
		default:
			return scryptParams{}, false
		}
		seen++
	}
	// Reject parameters that are missing or absurdly expensive: a tampered
	// row must not be able to make verification allocate gigabytes.
	if seen != 3 || params.logN > 20 || params.r > 32 || params.p > 16 {
		return scryptParams{}, false
	}
	return params, true
}

// dummyPasswordHash is verified against when a login targets an unknown
// account so that response timing does not reveal which emails exist.
var dummyPasswordHash = func() string {
	hash, err := hashPasswordWithSalt("divevault-dummy-password", make([]byte, scryptSaltLen), currentScryptParams)
	if err != nil {
		panic(err)
	}
	return hash
}()

// BurnPasswordCheck performs an equivalent amount of work to VerifyPassword.
func BurnPasswordCheck(password string) {
	_ = VerifyPassword(password, dummyPasswordHash)
}

// HashToken returns a hex SHA-256 digest used to store bearer secrets at rest.
func HashToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func hashPasswordWithSalt(password string, salt []byte, params scryptParams) (string, error) {
	digest, err := scryptKey(password, salt, params, scryptKeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("scrypt$ln=%d,r=%d,p=%d$%s$%s", params.logN, params.r, params.p, hex.EncodeToString(salt), hex.EncodeToString(digest)), nil
}

func scryptKey(password string, salt []byte, params scryptParams, keyLen int) ([]byte, error) {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return scrypt.Key([]byte(password), salt, 1<<params.logN, params.r, params.p, keyLen)
}

func IssueSessionToken(userID string, email string, role string, tokenVersion int, secret string, issuer string, audience string, ttlSeconds int) (string, error) {
	if ttlSeconds < 300 {
		ttlSeconds = 300
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":        userID,
		"sid":        "session_" + randomHex(16),
		"email":      email,
		"role":       role,
		"token_type": "session_token",
		"tv":         tokenVersion,
		"iat":        now.Unix(),
		"nbf":        now.Unix(),
		"exp":        now.Add(time.Duration(ttlSeconds) * time.Second).Unix(),
		"iss":        issuer,
		"aud":        audience,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func randomHex(bytes int) string {
	value := make([]byte, bytes)
	if _, err := rand.Read(value); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(value)
}
