package auth

import (
	"context"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
)

type repository interface {
	Create(context.Context, string, []byte) (auth.User, error)
	EnsureAdmin(context.Context, string, []byte) error
	FindByEmail(context.Context, string) (auth.User, []byte, error)
	ProviderUser(context.Context, auth.Identity) (auth.User, error)
	SaveSession(context.Context, []byte, string, time.Time) error
	SessionUser(context.Context, []byte) (auth.User, error)
	Logout(context.Context, []byte) error
	LimitAttempts(context.Context, []byte, int) error
	SaveAttempt(context.Context, auth.Attempt) error
	ConsumeAttempt(context.Context, auth.Attempt) (string, error)
}

type txManager interface {
	Do(context.Context, func(context.Context) error) error
}

type carts interface {
	MergeGuest(ctx context.Context, userID, guestToken string) error
}

type gateway interface {
	AuthorizationURL(provider, redirect, state, challenge string) (string, error)
	Exchange(ctx context.Context, provider string, input auth.Exchange, verifier string) (auth.Identity, error)
}
