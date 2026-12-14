package http

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anthology/internal/auth"

	"github.com/google/uuid"
)

func TestAuthMiddleware(t *testing.T) {
	user := &auth.User{ID: uuid.New(), Email: "user@example.com"}
	for _, tt := range []struct {
		name, cookie string
		repo         *authRepoStub
		wantStatus   int
	}{
		{"missing cookie", "", repoWithSession(user), http.StatusUnauthorized},
		{"invalid session", "token", &authRepoStub{}, http.StatusUnauthorized},
		{"valid session", "token", repoWithSession(user), http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := auth.NewService(tt.repo, time.Hour, nil)
			next := newAuthMiddleware(service, newTestLogger())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := UserFromContext(r.Context()); got == nil || got.Email != user.Email {
					t.Fatalf("expected user %q in context, got %+v", user.Email, got)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/items", nil)
			if tt.cookie != "" {
				addRequestCookie(req, sessionCookieName, tt.cookie)
			}
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestSameOriginMiddleware(t *testing.T) {
	const site = "http://anthology.example.test"
	const secureSite = "https://anthology.example.test"
	const frontend = "http://localhost:4200"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	for _, tt := range []struct {
		name, method, target string
		allowed              []string
		headers              http.Header
		want                 int
	}{
		{
			name: "safe method without origin", method: http.MethodGet, target: site + "/api/items",
			want: http.StatusNoContent,
		},
		{
			name: "unsafe method without origin", method: http.MethodPost, target: site + "/api/items",
			want: http.StatusForbidden,
		},
		{
			name: "configured frontend", method: http.MethodPost, target: "http://localhost:8080/api/items",
			allowed: []string{frontend}, headers: http.Header{"Origin": {frontend}}, want: http.StatusNoContent,
		},
		{
			name: "forwarded HTTPS", method: http.MethodDelete, target: site + "/api/session",
			headers: http.Header{"X-Forwarded-Proto": {"https"}, "Origin": {secureSite}}, want: http.StatusNoContent,
		},
		{
			name: "referer fallback", method: http.MethodPost, target: secureSite + "/api/items",
			headers: http.Header{"Referer": {secureSite + "/items/new"}}, want: http.StatusNoContent,
		},
		{
			name: "cross-site referer", method: http.MethodPost, target: secureSite + "/api/items",
			headers: http.Header{"Referer": {"https://evil.example.test/attack"}}, want: http.StatusForbidden,
		},
		{
			name: "invalid forwarded proto ignored", method: http.MethodPost, target: site + "/api/items",
			headers: http.Header{"X-Forwarded-Proto": {"gopher"}, "Origin": {site}}, want: http.StatusNoContent,
		},
		{
			name: "cross-site origin", method: http.MethodPost, target: "http://localhost:8080/api/items",
			allowed: []string{frontend}, headers: http.Header{"Origin": {"https://evil.example.test"}}, want: http.StatusForbidden,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			req.Header = tt.headers
			rec := httptest.NewRecorder()
			newSameOriginMiddleware(tt.allowed)(next).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestSlogMiddlewareEmitsDebugAccessLog(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	next := newSlogMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	next.ServeHTTP(rec, req)

	logs := buf.String()
	if !strings.Contains(logs, "http request") {
		t.Fatalf("log output = %q, want request log", logs)
	}
	if !strings.Contains(logs, "path=/health") {
		t.Fatalf("log output = %q, want path", logs)
	}
	if !strings.Contains(logs, "status=204") {
		t.Fatalf("log output = %q, want status", logs)
	}
	if !strings.Contains(logs, "level=DEBUG") {
		t.Fatalf("log output = %q, want debug level", logs)
	}
}

func TestSlogMiddlewareElevatesClientAndServerErrors(t *testing.T) {
	tests := []struct {
		name  string
		code  int
		level string
	}{
		{name: "client error", code: http.StatusNotFound, level: "level=WARN"},
		{name: "server error", code: http.StatusInternalServerError, level: "level=ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
			next := newSlogMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
			}))

			req := httptest.NewRequest(http.MethodGet, "/missing", nil)
			rec := httptest.NewRecorder()

			next.ServeHTTP(rec, req)

			if logs := buf.String(); !strings.Contains(logs, tt.level) {
				t.Fatalf("log output = %q, want %s", logs, tt.level)
			}
		})
	}
}
