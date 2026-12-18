package http

import (
	"context"
	"time"

	"anthology/internal/auth"

	"github.com/google/uuid"
)

type authRepoStub struct {
	auth.Repository
	findUserErr      error
	findSessionErr   error
	createSessionErr error
	session          *auth.Session
	user             *auth.User
	deletedID        uuid.UUID
}

func repoWithSession(user *auth.User) *authRepoStub {
	return &authRepoStub{
		session: &auth.Session{ID: uuid.New(), ExpiresAt: time.Now().Add(time.Hour)},
		user:    user,
	}
}

func (r *authRepoStub) FindUserByOAuth(context.Context, string, string) (*auth.User, error) {
	return nil, r.findUserErr
}

func (r *authRepoStub) CreateUser(_ context.Context, user auth.User) (auth.User, error) {
	return user, nil
}

func (r *authRepoStub) CreateSession(context.Context, auth.Session, string) error {
	return r.createSessionErr
}

func (r *authRepoStub) FindSessionByTokenHash(context.Context, string) (*auth.Session, *auth.User, error) {
	return r.session, r.user, r.findSessionErr
}

func (r *authRepoStub) DeleteSession(_ context.Context, id uuid.UUID) error {
	r.deletedID = id
	return nil
}
