package http

import (
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"anthology/internal/auth"
)

const (
	sessionCookieName = "anthology_session"
	sessionCookieTTL  = 12 * time.Hour
)

// SessionHandler manages OAuth-authenticated sessions using HttpOnly cookies.
type SessionHandler struct {
	authService  *auth.Service
	secureCookie bool
	logger       *slog.Logger
}

// NewSessionHandler returns a handler for OAuth session management.
func NewSessionHandler(authService *auth.Service, env string, logger *slog.Logger) *SessionHandler {
	return &SessionHandler{
		authService:  authService,
		secureCookie: !strings.EqualFold(env, "development"),
		logger:       logger,
	}
}

// Status reports whether the request holds a valid session and returns user info.
func (h *SessionHandler) Status(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
		})
		return
	}

	user, err := h.authService.ValidateSession(r.Context(), cookie.Value)
	if err != nil {
		h.logger.Error("session validation error", "error", err)
		writeError(w, http.StatusServiceUnavailable, "session temporarily unavailable")
		return
	}

	if user == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          profile(user),
	})
}

// Logout removes the session cookie and deletes the session from the database.
func (h *SessionHandler) Logout(w http.ResponseWriter, r *http.Request) {
	hadSession := false

	// Delete session from database if auth service is configured
	if h.authService != nil {
		cookie, err := r.Cookie(sessionCookieName)
		if err == nil && cookie.Value != "" {
			hadSession = true
			if err := h.authService.DeleteSession(r.Context(), cookie.Value); err != nil {
				h.logger.Error("failed to delete session", "error", err)
			}
		}
	}

	// Clear the cookie
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is disabled only when APP_ENV=development, for plain-HTTP local use
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})

	h.logger.Info("session logout", "had_session", hadSession)
	w.WriteHeader(http.StatusNoContent)
}

// CurrentUser returns the authenticated user's information.
func (h *SessionHandler) CurrentUser(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, profile(UserFromContext(r.Context())))
}

type publicUser struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatarUrl"`
}

func profile(user *auth.User) publicUser {
	return publicUser{ID: user.ID.String(), Name: user.Name, Email: user.Email, AvatarURL: user.AvatarURL}
}

// clientIPFromRequest returns the host part of r.RemoteAddr for the session's
// ip_address column. It is the direct peer (in production, the reverse proxy),
// not necessarily the end user. Forwarding headers such as X-Forwarded-For are
// deliberately ignored because a client can set them; the value is only
// recorded for reference and is not used for any access decision.
func clientIPFromRequest(r *http.Request) string {
	ip := r.RemoteAddr

	host, _, err := net.SplitHostPort(ip)
	if err == nil {
		return host
	}

	return ip
}
