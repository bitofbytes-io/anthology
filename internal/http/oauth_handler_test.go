package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"anthology/internal/auth"
	"anthology/internal/metrics"
)

// encodeOAuthState creates a base64-encoded JSON state payload for testing
func encodeOAuthState(state, redirectTo string) string {
	payload := oauthStatePayload{State: state, RedirectTo: redirectTo}
	data, _ := json.Marshal(payload)
	return base64.RawURLEncoding.EncodeToString(data)
}

type fakeGoogleAuthenticator struct {
	authURLBase    string
	lastState      string
	exchangeClaims *auth.GoogleClaims
	exchangeErr    error
	allowEmail     bool
}

func (f *fakeGoogleAuthenticator) AuthURL(state string) string {
	f.lastState = state
	if f.authURLBase == "" {
		f.authURLBase = "https://accounts.google.com/auth?state="
	}
	return f.authURLBase + state
}

func (f *fakeGoogleAuthenticator) Exchange(ctx context.Context, code string) (*auth.GoogleClaims, error) {
	return f.exchangeClaims, f.exchangeErr
}

func (f *fakeGoogleAuthenticator) IsAllowed(claims *auth.GoogleClaims) bool {
	return f.allowEmail
}

func TestOAuthInitiateGoogleSetsStateCookieAndRedirects(t *testing.T) {
	google := &fakeGoogleAuthenticator{allowEmail: true}
	logger := newTestLogger()
	handler := NewOAuthHandler(google, nil, "http://frontend.test", "development", logger)
	handler.metrics = metrics.New()

	req := httptest.NewRequest(http.MethodGet, "/api/auth/google?redirectTo=/items", nil)
	rec := httptest.NewRecorder()

	handler.InitiateGoogle(rec, req)
	assertOAuthFailureMetric(t, handler.metrics, "")

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected status 307, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	var stateCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == oauthStateCookieName {
			stateCookie = c
			break
		}
	}
	if stateCookie == nil || stateCookie.Value == "" {
		t.Fatal("expected state cookie to be set")
	}

	// Decode the base64 JSON state to verify it contains the cookie value and redirectTo
	stateBytes, err := base64.RawURLEncoding.DecodeString(google.lastState)
	if err != nil {
		t.Fatalf("failed to decode state: %v", err)
	}
	var statePayload oauthStatePayload
	if err := json.Unmarshal(stateBytes, &statePayload); err != nil {
		t.Fatalf("failed to parse state JSON: %v", err)
	}
	if statePayload.State != stateCookie.Value {
		t.Fatalf("expected state to match cookie value %q, got %q", stateCookie.Value, statePayload.State)
	}
	if statePayload.RedirectTo != "/items" {
		t.Fatalf("expected redirectTo to be /items, got %q", statePayload.RedirectTo)
	}

	location := rec.Header().Get("Location")
	if location != google.authURLBase+google.lastState {
		t.Fatalf("expected redirect to %q, got %q", google.authURLBase+google.lastState, location)
	}
}

type oauthCallbackCase struct {
	name, state, cookie, query         string
	google                             fakeGoogleAuthenticator
	repo                               authRepoStub
	wantError, wantMessage, wantMetric string
}

func (tt oauthCallbackCase) run(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	service := auth.NewService(&tt.repo, time.Hour, nil)
	handler := NewOAuthHandler(&tt.google, service, "http://frontend.test", "development", newTestLogger())
	handler.metrics = metrics.New()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/google/callback?state="+url.QueryEscape(tt.state)+"&"+tt.query, nil)
	if tt.cookie != "" {
		addRequestCookie(req, oauthStateCookieName, tt.cookie)
	}
	rec := httptest.NewRecorder()
	handler.CallbackGoogle(rec, req)
	assertOAuthFailureMetric(t, handler.metrics, tt.wantMetric)
	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected status 307, got %d", rec.Code)
	}
	return rec
}

func TestOAuthCallbackRejections(t *testing.T) {
	state := encodeOAuthState("abc", "")
	verified := &auth.GoogleClaims{Email: "user@example.com", EmailVerified: true, Sub: "sub"}
	allowed := fakeGoogleAuthenticator{exchangeClaims: verified, allowEmail: true}

	for _, tt := range []oauthCallbackCase{
		{
			name: "missing state cookie", state: state, query: "code=123",
			wantError: "invalid_request", wantMetric: "state",
		},
		{
			name: "invalid base64", state: "%%%", cookie: "abc", query: "code=123",
			wantError: "invalid_request", wantMetric: "state",
		},
		{
			name: "invalid JSON", state: base64.RawURLEncoding.EncodeToString([]byte("not JSON")), cookie: "abc", query: "code=123",
			wantError: "invalid_request", wantMetric: "state",
		},
		{
			name: "state mismatch", state: state, cookie: "other", query: "code=123",
			wantError: "invalid_request", wantMetric: "state",
		},
		{
			name: "provider denied", state: state, cookie: "abc", query: "error=access_denied&error_description=Denied",
			wantError: "access_denied", wantMessage: "Denied", wantMetric: "provider_denied",
		},
		{
			name: "missing code", state: state, cookie: "abc",
			wantError: "invalid_request", wantMetric: "state",
		},
		{
			name: "exchange failed", state: state, cookie: "abc", query: "code=123",
			google:    fakeGoogleAuthenticator{exchangeErr: errors.New("exchange failed")},
			wantError: "exchange_error", wantMetric: "exchange",
		},
		{
			name: "unverified email", state: state, cookie: "abc", query: "code=123",
			google:    fakeGoogleAuthenticator{exchangeClaims: &auth.GoogleClaims{Email: verified.Email}, allowEmail: true},
			wantError: "email_not_verified", wantMetric: "not_allowed",
		},
		{
			name: "unauthorized email", state: state, cookie: "abc", query: "code=123",
			google:    fakeGoogleAuthenticator{exchangeClaims: verified},
			wantError: "access_denied", wantMetric: "not_allowed",
		},
		{
			name: "user lookup failed", state: state, cookie: "abc", query: "code=123",
			google: allowed, repo: authRepoStub{findUserErr: errors.New("db down")},
			wantError: "internal_error", wantMetric: "internal",
		},
		{
			name: "session creation failed", state: state, cookie: "abc", query: "code=123",
			google: allowed, repo: authRepoStub{createSessionErr: errors.New("session fail")},
			wantError: "internal_error", wantMetric: "internal",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := tt.run(t)
			location, err := url.Parse(rec.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			if location.Scheme != "http" || location.Host != "frontend.test" || location.Path != "/login" || location.Query().Get("error") != tt.wantError {
				t.Fatalf("redirect = %q, want frontend login with error %q", location, tt.wantError)
			}
			if tt.wantMessage != "" && location.Query().Get("message") != tt.wantMessage {
				t.Fatalf("redirect = %q, want message %q", location, tt.wantMessage)
			}
		})
	}
}

func TestOAuthCallbackSuccess(t *testing.T) {
	google := fakeGoogleAuthenticator{
		exchangeClaims: &auth.GoogleClaims{Email: "user@example.com", EmailVerified: true, Sub: "sub", Name: "User"},
		allowEmail:     true,
	}
	for _, tt := range []struct {
		name, redirectTo, want string
	}{
		{"frontend path", "/items", "http://frontend.test/items"},
		{"external URL sanitized", "https://evil.test", "http://frontend.test/"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			state := encodeOAuthState("abc", tt.redirectTo)
			callback := oauthCallbackCase{google: google, state: state, cookie: "abc", query: "code=123"}
			rec := callback.run(t)
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Fatalf("redirect = %q, want %q", got, tt.want)
			}
			for _, c := range rec.Result().Cookies() {
				if c.Name == sessionCookieName && c.Value != "" {
					return
				}
			}
			t.Fatal("expected session cookie to be set")
		})
	}
}

func TestIsValidRedirectPath(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		valid bool
	}{
		// Valid paths
		{"root", "/", true},
		{"simple path", "/items", true},
		{"nested path", "/items/123", true},
		{"path with query", "/items?page=1", true},
		{"path with fragment", "/items#section", true},

		// Invalid - empty
		{"empty string", "", false},

		// Invalid - absolute URLs / open redirect attempts
		{"http URL", "http://evil.com", false},
		{"https URL", "https://evil.com", false},
		{"protocol-relative", "//evil.com", false},
		{"protocol-relative with path", "//evil.com/path", false},

		// Invalid - encoded bypass attempts
		{"encoded double slash", "/%2f%2fevil.com", false},
		{"encoded slash", "/%2fevil.com", false},
		// Note: double-encoded is safe - after one decode it's /%2f%2fevil.com (literal path)
		{"double encoded is safe", "/%252f%252fevil.com", true},

		// Invalid - no leading slash
		{"no leading slash", "items", false},
		{"relative path", "items/123", false},

		// Invalid - other schemes
		{"javascript protocol", "javascript:alert(1)", false},
		{"data protocol", "data:text/html,<script>", false},

		// Edge cases
		{"backslash", "\\\\evil.com", false},
		{"mixed slashes", "/\\evil.com", true}, // This is OK - just a weird but safe path
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isValidRedirectPath(tt.path)
			if got != tt.valid {
				t.Errorf("isValidRedirectPath(%q) = %v, want %v", tt.path, got, tt.valid)
			}
		})
	}
}

func assertOAuthFailureMetric(t *testing.T, m *metrics.Metrics, reason string) {
	t.Helper()
	var samples []string
	for _, line := range strings.Split(scrapeMetrics(t, m), "\n") {
		if strings.HasPrefix(line, "anthology_oauth_failures_total{") {
			samples = append(samples, line)
		}
	}
	if reason == "" {
		if len(samples) != 0 {
			t.Fatalf("successful login recorded failures: %v", samples)
		}
		return
	}
	want := `anthology_oauth_failures_total{provider="google",reason="` + reason + `"} 1`
	if len(samples) != 1 || samples[0] != want {
		t.Fatalf("OAuth failure samples = %v, want exactly %q", samples, want)
	}
}
