package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type repoStub struct {
	Repository
	findUserByOAuth       func(ctx context.Context, provider, providerID string) (*User, error)
	createUser            func(ctx context.Context, user User) (User, error)
	updateUserLogin       func(ctx context.Context, id uuid.UUID, email, name, avatarURL string) error
	createSession         func(ctx context.Context, session Session, tokenHash string) error
	deleteExpiredSessions func(ctx context.Context) (int64, error)
	session               *Session
	user                  *User
	findSessionErr        error
	deletedID             uuid.UUID
}

func (r *repoStub) FindUserByOAuth(ctx context.Context, provider, providerID string) (*User, error) {
	if r.findUserByOAuth != nil {
		return r.findUserByOAuth(ctx, provider, providerID)
	}
	return nil, nil
}

func (r *repoStub) CreateUser(ctx context.Context, user User) (User, error) {
	if r.createUser != nil {
		return r.createUser(ctx, user)
	}
	return user, nil
}

func (r *repoStub) UpdateUserLogin(ctx context.Context, id uuid.UUID, email, name, avatarURL string) error {
	if r.updateUserLogin != nil {
		return r.updateUserLogin(ctx, id, email, name, avatarURL)
	}
	return nil
}

func (r *repoStub) CreateSession(ctx context.Context, session Session, tokenHash string) error {
	if r.createSession != nil {
		return r.createSession(ctx, session, tokenHash)
	}
	return nil
}

func (r *repoStub) FindSessionByTokenHash(context.Context, string) (*Session, *User, error) {
	return r.session, r.user, r.findSessionErr
}

func (r *repoStub) DeleteSession(_ context.Context, id uuid.UUID) error {
	r.deletedID = id
	return nil
}

func (r *repoStub) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	if r.deleteExpiredSessions != nil {
		return r.deleteExpiredSessions(ctx)
	}
	return 0, nil
}

func TestServiceCreateOrUpdateUserExisting(t *testing.T) {
	userID := uuid.New()
	existing := &User{
		ID:              userID,
		Email:           "old@example.com",
		Name:            "Old Name",
		AvatarURL:       "old.png",
		OAuthProvider:   "google",
		OAuthProviderID: "sub-123",
	}
	var updatedEmail, updatedName, updatedAvatar string

	repo := &repoStub{
		findUserByOAuth: func(ctx context.Context, provider, providerID string) (*User, error) {
			return existing, nil
		},
		updateUserLogin: func(ctx context.Context, id uuid.UUID, email, name, avatarURL string) error {
			if id != userID {
				return errors.New("unexpected id")
			}
			updatedEmail = email
			updatedName = name
			updatedAvatar = avatarURL
			return nil
		},
	}
	svc := NewService(repo, time.Hour, nil)

	claims := &GoogleClaims{
		Sub:     "sub-123",
		Email:   "user@example.com",
		Name:    "New Name",
		Picture: "new.png",
	}

	user, err := svc.CreateOrUpdateUser(context.Background(), claims)
	if err != nil {
		t.Fatalf("CreateOrUpdateUser returned error: %v", err)
	}
	if user.Name != "New Name" || user.AvatarURL != "new.png" {
		t.Fatalf("expected updated profile, got name=%q avatar=%q", user.Name, user.AvatarURL)
	}
	if updatedName != "New Name" || updatedAvatar != "new.png" {
		t.Fatalf("expected UpdateUserLogin to be called with new profile, got name=%q avatar=%q", updatedName, updatedAvatar)
	}
	// The stored email follows the Google account, so the session allowlist
	// check sees the address that was just approved at sign-in.
	if updatedEmail != "user@example.com" || user.Email != "user@example.com" {
		t.Fatalf("expected email to be refreshed to user@example.com, got stored=%q returned=%q", updatedEmail, user.Email)
	}
}

func TestServiceCreateOrUpdateUserCreatesNew(t *testing.T) {
	var created User
	repo := &repoStub{
		createUser: func(ctx context.Context, user User) (User, error) {
			created = user
			return user, nil
		},
	}
	svc := NewService(repo, time.Hour, nil)

	claims := &GoogleClaims{
		Sub:     "sub-999",
		Email:   "new@example.com",
		Name:    "New User",
		Picture: "avatar.png",
	}

	user, err := svc.CreateOrUpdateUser(context.Background(), claims)
	if err != nil {
		t.Fatalf("CreateOrUpdateUser returned error: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected CreateUser to receive a user ID")
	}
	if created.Email != claims.Email || created.Name != claims.Name || created.AvatarURL != claims.Picture {
		t.Fatalf("expected CreateUser to receive claims data, got %+v", created)
	}
	if user.Email != claims.Email || user.OAuthProvider != "google" || user.OAuthProviderID != claims.Sub {
		t.Fatalf("unexpected created user: %+v", user)
	}
}

func TestServiceCreateOrUpdateUserFindError(t *testing.T) {
	repo := &repoStub{
		findUserByOAuth: func(ctx context.Context, provider, providerID string) (*User, error) {
			return nil, errors.New("boom")
		},
	}
	svc := NewService(repo, time.Hour, nil)

	_, err := svc.CreateOrUpdateUser(context.Background(), &GoogleClaims{Sub: "sub"})
	if err == nil || !strings.Contains(err.Error(), "find user") {
		t.Fatalf("expected find user error, got %v", err)
	}
}

func TestServiceCreateSessionStoresHash(t *testing.T) {
	var storedHash string
	var storedSession Session
	repo := &repoStub{
		createSession: func(ctx context.Context, session Session, tokenHash string) error {
			storedHash = tokenHash
			storedSession = session
			return nil
		},
	}
	svc := NewService(repo, time.Hour, nil)

	longUA := strings.Repeat("a", 600)
	longIP := strings.Repeat("b", 60)
	userID := uuid.New()
	token, err := svc.CreateSession(context.Background(), userID, longUA, longIP)
	if err != nil {
		t.Fatalf("CreateSession returned error: %v", err)
	}
	if token == "" {
		t.Fatal("expected token to be returned")
	}
	if storedHash != hashToken(token) {
		t.Fatalf("expected token hash to match, got %q", storedHash)
	}
	if storedSession.UserID != userID {
		t.Fatalf("expected session user ID %s, got %s", userID, storedSession.UserID)
	}
	if len(storedSession.UserAgent) != 512 {
		t.Fatalf("expected user agent to be truncated to 512, got %d", len(storedSession.UserAgent))
	}
	if len(storedSession.IPAddress) != 45 {
		t.Fatalf("expected ip address to be truncated to 45, got %d", len(storedSession.IPAddress))
	}
}

func TestServiceValidateSession(t *testing.T) {
	valid := &Session{ID: uuid.New(), ExpiresAt: time.Now().Add(time.Hour)}
	expired := &Session{ID: uuid.New(), ExpiresAt: time.Now().Add(-time.Hour)}
	kept := &User{ID: uuid.New(), Email: "Kept@Example.com"}
	removed := &User{ID: uuid.New(), Email: "removed@example.com"}
	allowed := NewAllowlist(nil, []string{"kept@example.com"}).AllowsEmail

	for _, tt := range []struct {
		name, token string
		session     *Session
		user        *User
		allowed     func(string) bool
		findErr     error
		wantUser    *User
		wantDeleted uuid.UUID
	}{
		{name: "empty token", session: valid, user: kept},
		{name: "expired", token: "token", session: expired, user: kept, wantDeleted: expired.ID},
		{name: "valid", token: "token", session: valid, user: kept, wantUser: new(*kept)},
		{name: "removed from allowlist", token: "token", session: valid, user: removed, allowed: allowed, wantDeleted: valid.ID},
		{name: "still allowlisted", token: "token", session: valid, user: kept, allowed: allowed, wantUser: new(*kept)},
		{name: "lookup failed", token: "token", findErr: errors.New("boom")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &repoStub{session: tt.session, user: tt.user, findSessionErr: tt.findErr}
			svc := NewService(repo, time.Hour, tt.allowed)
			user, err := svc.ValidateSession(t.Context(), tt.token)
			if tt.findErr != nil {
				if !errors.Is(err, tt.findErr) || !strings.Contains(err.Error(), "find session") {
					t.Fatalf("expected find session error, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("ValidateSession returned error: %v", err)
			}
			if !reflect.DeepEqual(user, tt.wantUser) {
				t.Errorf("user = %+v, want %+v", user, tt.wantUser)
			}
			if repo.deletedID != tt.wantDeleted {
				t.Errorf("deleted session = %s, want %s", repo.deletedID, tt.wantDeleted)
			}
		})
	}
}

func TestServiceDeleteSession(t *testing.T) {
	sessionID := uuid.New()
	repo := &repoStub{session: &Session{ID: sessionID}, user: &User{ID: uuid.New()}}
	svc := NewService(repo, time.Hour, nil)
	if err := svc.DeleteSession(t.Context(), "token"); err != nil {
		t.Fatalf("DeleteSession returned error: %v", err)
	}
	if repo.deletedID != sessionID {
		t.Fatalf("expected session %s to be deleted, got %s", sessionID, repo.deletedID)
	}
}

func TestServiceDeleteSessionMissing(t *testing.T) {
	svc := NewService(&repoStub{}, time.Hour, nil)
	if err := svc.DeleteSession(t.Context(), "token"); err != nil {
		t.Fatalf("DeleteSession returned error: %v", err)
	}
}

func TestServiceCleanupExpiredSessions(t *testing.T) {
	repo := &repoStub{
		deleteExpiredSessions: func(ctx context.Context) (int64, error) {
			return 3, nil
		},
	}
	svc := NewService(repo, time.Hour, nil)

	count, err := svc.CleanupExpiredSessions(context.Background())
	if err != nil {
		t.Fatalf("CleanupExpiredSessions returned error: %v", err)
	}
	if count != 3 {
		t.Fatalf("expected 3 expired sessions removed, got %d", count)
	}
}

func TestServiceScheduleSessionCleanupRunsAtStartupAndOnEachTick(t *testing.T) {
	calls := make(chan struct{}, 10)
	repo := &repoStub{
		deleteExpiredSessions: func(ctx context.Context) (int64, error) {
			calls <- struct{}{}
			return 1, nil
		},
	}
	svc := NewService(repo, time.Hour, nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.ScheduleSessionCleanup(ctx, 10*time.Millisecond, nil, nil)
		close(done)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-calls:
		case <-time.After(2 * time.Second):
			t.Fatalf("expected cleanup run %d", i+1)
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ScheduleSessionCleanup did not stop after cancel")
	}
}

func TestServiceScheduleSessionCleanupReportsEachRun(t *testing.T) {
	cleanupErr := errors.New("db unavailable")
	repo := &repoStub{
		deleteExpiredSessions: func(ctx context.Context) (int64, error) {
			return 0, cleanupErr
		},
	}
	svc := NewService(repo, time.Hour, nil)

	results := make(chan error, 10)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go svc.ScheduleSessionCleanup(ctx, 10*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)), func(err error) {
		results <- err
	})

	select {
	case err := <-results:
		if !errors.Is(err, cleanupErr) {
			t.Fatalf("onRun error = %v, want %v", err, cleanupErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected onRun to be called")
	}
}
