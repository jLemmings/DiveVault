package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jlemmings/divevault/backend/internal/store"
)

func TestRateLimitClientKeyGroupsIPv6By64(t *testing.T) {
	cases := map[string]string{
		"192.0.2.10":               "192.0.2.10",
		"2001:db8:1:2:aaaa::1":     "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:ffff::": "2001:db8:1:2::/64",
		"::ffff:192.0.2.10":        "::ffff:192.0.2.10",
		"unknown":                  "unknown",
	}
	for input, expected := range cases {
		if got := rateLimitClientKey(input); got != expected {
			t.Fatalf("rateLimitClientKey(%q) = %q, expected %q", input, got, expected)
		}
	}
	if rateLimitClientKey("2001:db8:1:2::1") == rateLimitClientKey("2001:db8:1:3::1") {
		t.Fatalf("different /64 networks must not share a key")
	}
}

func loginRequest(remoteAddr string, email string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":"guess-guess"}`, email)))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = remoteAddr
	return request
}

func TestLoginRateLimitCannotBeBypassedByRotatingIPv6Addresses(t *testing.T) {
	cfg := testConfig()
	cfg.RateLimitLoginPerWindow = 3
	cfg.RateLimitLoginPerAccountPerWindow = 1000
	cfg.RateLimitWindowSeconds = 60
	server := NewServer(cfg, slog.Default(), nil)
	var last int
	for i := 1; i <= 4; i++ {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, loginRequest(fmt.Sprintf("[2001:db8:5:6::%x]:443", i), fmt.Sprintf("diver%d@example.test", i)))
		last = response.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("fourth attempt from the same /64 returned %d, expected 429", last)
	}
}

func TestLoginIsRateLimitedPerAccountAcrossAddresses(t *testing.T) {
	cfg := testConfig()
	cfg.RateLimitLoginPerWindow = 1000
	cfg.RateLimitLoginPerAccountPerWindow = 2
	cfg.RateLimitWindowSeconds = 60
	server := NewServer(cfg, slog.Default(), nil)
	var last int
	for i := 1; i <= 3; i++ {
		response := httptest.NewRecorder()
		// Same account, different clients, and differently cased email.
		email := "Victim@Example.test"
		if i == 2 {
			email = " victim@example.test "
		}
		server.ServeHTTP(response, loginRequest(fmt.Sprintf("198.51.100.%d:1000", i), email))
		last = response.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("third attempt on the same account returned %d, expected 429", last)
	}
	// Another account is unaffected.
	response := httptest.NewRecorder()
	server.ServeHTTP(response, loginRequest("198.51.100.9:1000", "other@example.test"))
	if response.Code == http.StatusTooManyRequests {
		t.Fatalf("unrelated account was rate limited")
	}
}

func TestFixedWindowLimiterRefusesNewKeysWhenFullInsteadOfResetting(t *testing.T) {
	limiter := newFixedWindowLimiter()
	limiter.Allow("victim", 1, 60)
	if ok, _ := limiter.Allow("victim", 1, 60); ok {
		t.Fatalf("victim key should be over its limit")
	}
	limiter.mu.Lock()
	reset := time.Now().Add(time.Minute)
	for i := len(limiter.windows); i < maxRateLimitKeys; i++ {
		limiter.windows[fmt.Sprintf("spray-%d", i)] = rateWindow{ResetAt: reset, Count: 1}
	}
	limiter.mu.Unlock()

	if ok, retryAfter := limiter.Allow("brand-new", 5, 60); ok || retryAfter <= 0 {
		t.Fatalf("new key admitted into a full limiter: ok=%v retryAfter=%d", ok, retryAfter)
	}
	if ok, _ := limiter.Allow("victim", 1, 60); ok {
		t.Fatalf("existing counters were reset by key spraying")
	}
}

func TestClientIPIgnoresXRealIP(t *testing.T) {
	cfg := testConfig()
	cfg.TrustForwardedHeaders = true
	server := NewServer(cfg, slog.Default(), nil)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Real-IP", "203.0.113.50")
	if got := server.clientIP(request); got != "10.0.0.5" {
		t.Fatalf("clientIP = %q, X-Real-IP must not be trusted", got)
	}
}

func TestRoutePolicyRejectsSignedOutSession(t *testing.T) {
	user := &store.AuthUser{ID: "user_a", Email: "a@example.test", Role: "user", IsActive: true}
	server := securityTestServer(map[string]*store.AuthUser{user.ID: user})
	revoked := map[string]bool{}
	server.sessionRevoked = func(_ context.Context, sessionID string) (bool, error) {
		return revoked[sessionID], nil
	}
	token := sessionToken(t, user)
	ctx, recorder, ok := policyRequest(t, server, route("GET", "/api/dives", AuthPrincipal, nil), token)
	if !ok {
		t.Fatalf("fresh session rejected: %d", recorder.Code)
	}
	revoked[ctx.Claims["sid"].(string)] = true
	if _, recorder, ok := policyRequest(t, server, route("GET", "/api/dives", AuthPrincipal, nil), token); ok || recorder.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out session: ok=%v status=%d", ok, recorder.Code)
	}
}

func TestLogoutRequiresBrowserSession(t *testing.T) {
	for _, candidate := range APIRoutes() {
		if candidate.Method == http.MethodPost && candidate.Path == "/api/auth/logout" {
			if candidate.Auth != AuthBrowserSession {
				t.Fatalf("logout auth policy = %s", candidate.Auth)
			}
			return
		}
	}
	t.Fatalf("logout route is not registered")
}

func TestRegisterRejectsCommonPasswords(t *testing.T) {
	server := NewServer(testConfig(), slog.Default(), nil)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"new@example.test","password":"Password123"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "too common") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
