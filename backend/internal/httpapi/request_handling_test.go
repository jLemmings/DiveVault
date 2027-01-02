package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jlemmings/divevault/backend/internal/store"
)

// A chunked upload has no Content-Length, so the size check in applyRoutePolicy
// cannot see it; the limit trips while the handler reads the body and must
// still answer 413, not 400 "Invalid ...".
func TestChunkedBodyOverLimitReturns413(t *testing.T) {
	user := &store.AuthUser{ID: "user_chunked", Email: "chunked@example.test", Role: "user", IsActive: true}
	server := securityTestServer(map[string]*store.AuthUser{user.ID: user})
	server.cfg.MaxCSVImportBytes = 8
	server.sessionRevoked = func(context.Context, string) (bool, error) { return false, nil }

	request := httptest.NewRequest(http.MethodPost, "/api/imports/csv", io.NopCloser(strings.NewReader("started_at,duration_seconds\n")))
	request.ContentLength = -1
	request.Header.Set("Content-Type", "text/csv")
	request.Header.Set("Authorization", "Bearer "+sessionToken(t, user))
	response := httptest.NewRecorder()

	server.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d body = %s, expected 413", response.Code, response.Body.String())
	}
}

func TestRejectBodyKeepsBadRequestForOtherErrors(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx := &Context{ResponseWriter: recorder, Request: httptest.NewRequest(http.MethodPost, "/", nil), Server: NewServer(testConfig(), nil, nil)}

	ctx.RejectBody(errors.New("unexpected EOF"), "Invalid JSON")

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "Invalid JSON") {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

// Route policy matches media types case-insensitively, so handlers that branch
// on the media type must see the same lowercased value.
func TestRequestMediaTypeIsCaseInsensitive(t *testing.T) {
	cases := map[string]string{
		"Application/JSON":                "application/json",
		"application/json; charset=utf-8": "application/json",
		"Application/Zip":                 "application/zip",
		"":                                "",
		"not a media type;;":              "",
	}
	for header, expected := range cases {
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		request.Header.Set("Content-Type", header)
		if got := requestMediaType(request); got != expected {
			t.Errorf("requestMediaType(%q) = %q, expected %q", header, got, expected)
		}
	}
}

func TestDiveListLimitIsNeverZero(t *testing.T) {
	cases := []struct {
		value    string
		maxValue int
		expected int
	}{
		{"", 200, 100},
		{"0", 200, 100},
		{"-5", 200, 100},
		{"50", 200, 50},
		{"250", 200, 200},
		{"0", 20, 20},
	}
	for _, tc := range cases {
		if got := diveListLimit(tc.value, tc.maxValue); got != tc.expected {
			t.Errorf("diveListLimit(%q, %d) = %d, expected %d", tc.value, tc.maxValue, got, tc.expected)
		}
	}
}
