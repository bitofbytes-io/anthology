package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"anthology/internal/auth"

	"github.com/google/uuid"
)

func TestSessionHandlerStatus(t *testing.T) {
	user := &auth.User{ID: uuid.New(), Email: "user@example.com", Name: "User", AvatarURL: "avatar.png"}
	for _, tt := range []struct {
		name, cookie  string
		repo          *authRepoStub
		authenticated bool
	}{
		{"missing cookie", "", repoWithSession(user), false},
		{"invalid session", "token", &authRepoStub{}, false},
		{"valid session", "token", repoWithSession(user), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewSessionHandler(auth.NewService(tt.repo, time.Hour, nil), "development", newTestLogger())
			req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
			if tt.cookie != "" {
				addRequestCookie(req, sessionCookieName, tt.cookie)
			}
			rec := httptest.NewRecorder()
			handler.Status(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", rec.Code)
			}
			var response map[string]any
			if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
				t.Fatalf("decode session: %v", err)
			}
			if got := response["authenticated"]; got != tt.authenticated {
				t.Fatalf("expected authenticated=%t, got %v", tt.authenticated, got)
			}
			if tt.authenticated {
				got, ok := response["user"].(map[string]any)
				if !ok || got["email"] != user.Email {
					t.Fatalf("expected user email %q, got %v", user.Email, response["user"])
				}
			}
		})
	}
}

func TestSessionStoreFailure(t *testing.T) {
	service := auth.NewService(&authRepoStub{findSessionErr: errors.New("offline")}, time.Hour, nil)
	handler := NewSessionHandler(service, "development", newTestLogger())
	protected := newAuthMiddleware(service, newTestLogger())(http.HandlerFunc(handler.CurrentUser))
	for path, endpoint := range map[string]http.Handler{
		"/api/session": http.HandlerFunc(handler.Status),
		"/api/me":      protected,
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		addRequestCookie(req, sessionCookieName, "token")
		rec := httptest.NewRecorder()
		endpoint.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s returned %d, want 503", path, rec.Code)
		}
	}
}

func TestSessionHandlerLogoutDeletesSession(t *testing.T) {
	repo := repoWithSession(&auth.User{ID: uuid.New()})
	handler := NewSessionHandler(auth.NewService(repo, time.Hour, nil), "development", newTestLogger())
	req := httptest.NewRequest(http.MethodDelete, "/api/session", nil)
	addRequestCookie(req, sessionCookieName, "token")
	handler.Logout(httptest.NewRecorder(), req)
	if repo.deletedID != repo.session.ID {
		t.Fatalf("expected session %s to be deleted, got %s", repo.session.ID, repo.deletedID)
	}
}

func TestClientIPFromRequest(t *testing.T) {
	for _, tc := range []struct {
		name, remote, forwarded, want string
	}{
		{"address with port", "192.0.2.1:12345", "", "192.0.2.1"},
		{"ignore forwarding headers", "198.51.100.7:8080", "203.0.113.9", "198.51.100.7"},
		{"no port", "192.0.2.1", "", "192.0.2.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
				req.Header.Set("X-Real-IP", tc.forwarded)
			}
			if got := clientIPFromRequest(req); got != tc.want {
				t.Fatalf("client IP = %q, want %q", got, tc.want)
			}
		})
	}
}
