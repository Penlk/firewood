package auth

import (
	"context"
	"errors"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type UseCase struct {
	repo    repository
	tx      txManager
	carts   carts
	oauth   gateway
	origins []string
	hashers chan struct{}
}

func New(repo repository, tx txManager, checkout carts, client gateway, allowedOrigins []string) *UseCase {
	return &UseCase{
		repo: repo, tx: tx, carts: checkout, oauth: client, origins: allowedOrigins, hashers: make(chan struct{}, 4),
	}
}

func (u *UseCase) EnsureAdmin(ctx context.Context, email, password string) error {
	if email == "" && password == "" {
		return nil
	}
	credentials := auth.Credentials{Email: email, Password: password}
	normalized, err := credentials.Validate(true)
	if err != nil {
		return errors.New("invalid admin email or password")
	}
	return u.repo.EnsureAdmin(ctx, normalized, newPassword(password))
}

func (u *UseCase) Register(ctx context.Context, credentials auth.Credentials, guest string) (auth.Session, error) {
	email, err := credentials.Validate(true)
	if err != nil {
		return auth.Session{}, err
	}
	if err := u.limitPassword(ctx, "register", email); err != nil {
		return auth.Session{}, err
	}
	hash := newPassword(credentials.Password)
	<-u.hashers
	return u.signIn(ctx, guest, func(ctx context.Context) (auth.User, error) {
		return u.repo.Create(ctx, email, hash)
	})
}

func (u *UseCase) Login(ctx context.Context, credentials auth.Credentials, guest string) (auth.Session, error) {
	email, err := credentials.Validate(false)
	if err != nil {
		return auth.Session{}, err
	}
	if err := u.limitPassword(ctx, "login", email); err != nil {
		return auth.Session{}, err
	}
	user, hash, err := u.repo.FindByEmail(ctx, email)
	valid := err == nil && verifyPassword(credentials.Password, hash)
	<-u.hashers
	if err != nil {
		return auth.Session{}, err
	}
	if !valid {
		return auth.Session{}, problem.New(401, "invalid_credentials", "Неверная почта или пароль.")
	}
	return u.signIn(ctx, guest, func(context.Context) (auth.User, error) { return user, nil })
}

func (u *UseCase) limitPassword(ctx context.Context, action, email string) error {
	if err := u.repo.LimitAttempts(ctx, digest(action+":"+email), 5); err != nil {
		return err
	}
	select {
	case u.hashers <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (u *UseCase) signIn(ctx context.Context, guest string, account func(context.Context) (auth.User, error)) (auth.Session, error) {
	session := auth.Session{AccessToken: randomValue(), TokenType: "Bearer", ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
	err := u.tx.Do(ctx, func(ctx context.Context) error {
		user, err := account(ctx)
		if err != nil {
			return err
		}
		if guest != "" {
			if err := u.carts.MergeGuest(ctx, user.ID, guest); err != nil {
				return err
			}
		}
		session.User = user
		return u.repo.SaveSession(ctx, digest(session.AccessToken), user.ID, session.ExpiresAt)
	})
	if err != nil {
		return auth.Session{}, err
	}
	return session, nil
}

func (u *UseCase) Me(ctx context.Context, token string) (auth.User, error) {
	if token == "" {
		return auth.User{}, auth.ErrUnauthorized
	}
	return u.repo.SessionUser(ctx, digest(token))
}

func (u *UseCase) Authenticate(ctx context.Context, token string) (string, string, error) {
	user, err := u.Me(ctx, token)
	return user.ID, user.Role, err
}

func (u *UseCase) Logout(ctx context.Context, token string) error {
	if token == "" {
		return auth.ErrUnauthorized
	}
	return u.repo.Logout(ctx, digest(token))
}
