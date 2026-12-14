package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
)

func TestCredentials(t *testing.T) {
	input := auth.Credentials{Email: "   Buyer@Example.test ", Password: strings.Repeat("ё", 127) + " "}
	if email, err := input.Validate(true); err != nil || email != "buyer@example.test" {
		t.Fatal("valid email or 128-character password rejected")
	}
	stored := newPassword(input.Password)
	if !verifyPassword(input.Password, stored) || verifyPassword(strings.TrimSpace(input.Password), stored) {
		t.Fatal("password does not match exactly")
	}
	if verifyPassword(input.Password, nil) {
		t.Fatal("password login succeeded for an account without a password")
	}
	input.Password += "1"
	if _, err := input.Validate(true); err == nil {
		t.Fatal("129-character password accepted")
	}
}

type fakeTx struct{}

func (fakeTx) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type failingCart struct{}

func (failingCart) MergeGuest(context.Context, string, string) error {
	return errors.New("merge failed")
}

type fakeRepo struct {
	repository
	sessionSaved bool
}

func (r *fakeRepo) SaveSession(context.Context, []byte, string, time.Time) error {
	r.sessionSaved = true
	return nil
}

func TestNoSessionOnFailedMerge(t *testing.T) {
	repo := &fakeRepo{}
	uc := New(repo, fakeTx{}, failingCart{}, nil, nil)
	session, err := uc.signIn(context.Background(), "guest", func(context.Context) (auth.User, error) {
		return auth.User{ID: "user"}, nil
	})
	if err == nil || repo.sessionSaved || session.AccessToken != "" {
		t.Fatal("session issued despite failed cart merge")
	}
}

func TestOAuthCallbackAllowlist(t *testing.T) {
	uc := New(nil, nil, nil, nil, []string{"https://shop.test"})
	if err := uc.checkCallback("yandex", "https://shop.test/auth/callback/yandex"); err != nil {
		t.Fatal(err)
	}
	for _, redirect := range []string{
		"https://shop.test.example.org/auth/callback/yandex",
		"https://shop.test/auth/callback/vk",
		"https://shop.test/auth/callback/yandex?next=https://example.org",
	} {
		if err := uc.checkCallback("yandex", redirect); err == nil {
			t.Fatal("unregistered callback accepted")
		}
	}
}
