package auth

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

func (u *UseCase) checkCallback(provider, redirectURI string) error {
	if provider != "yandex" && provider != "vk" {
		return problem.New(400, "invalid_provider", "Неизвестный провайдер входа.")
	}
	for _, origin := range u.origins {
		if redirectURI == strings.TrimRight(origin, "/")+"/auth/callback/"+provider {
			return nil
		}
	}
	return problem.New(400, "invalid_redirect_uri", "Недопустимый адрес возврата после входа.")
}

func (u *UseCase) Start(ctx context.Context, provider, redirectURI, address string) (auth.OAuthStart, string, error) {
	if err := u.checkCallback(provider, redirectURI); err != nil {
		return auth.OAuthStart{}, "", err
	}
	state, browser, verifier := randomValue(), randomValue(), randomValue()
	challenge := base64.RawURLEncoding.EncodeToString(digest(verifier))
	target, err := u.oauth.AuthorizationURL(provider, redirectURI, state, challenge)
	if err != nil {
		return auth.OAuthStart{}, "", err
	}
	if err := u.repo.LimitAttempts(ctx, digest("oauth:"+address), 60); err != nil {
		return auth.OAuthStart{}, "", err
	}
	attempt := auth.Attempt{
		StateHash: digest(state), BrowserHash: digest(browser), Provider: provider,
		RedirectURI: redirectURI, Verifier: verifier, ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}
	if err := u.repo.SaveAttempt(ctx, attempt); err != nil {
		return auth.OAuthStart{}, "", err
	}
	return auth.OAuthStart{AuthorizationURL: target, State: state, ExpiresAt: attempt.ExpiresAt}, browser, nil
}

func (u *UseCase) Exchange(ctx context.Context, provider string, input auth.Exchange, browser, guest string) (auth.Session, error) {
	if err := u.checkCallback(provider, input.RedirectURI); err != nil {
		return auth.Session{}, err
	}
	if len(input.State) != 43 || len(browser) != 43 {
		return auth.Session{}, auth.ErrInvalidState
	}
	if strings.TrimSpace(input.Code) == "" || len(input.Code) > 2048 || len(input.DeviceID) > 2048 ||
		(provider == "vk" && input.DeviceID == "") || (provider == "yandex" && input.DeviceID != "") {
		return auth.Session{}, auth.ErrInvalidCode
	}
	verifier, err := u.repo.ConsumeAttempt(ctx, auth.Attempt{
		StateHash: digest(input.State), BrowserHash: digest(browser), Provider: provider, RedirectURI: input.RedirectURI,
	})
	if err != nil {
		return auth.Session{}, err
	}
	profile, err := u.oauth.Exchange(ctx, provider, input, verifier)
	if err != nil {
		return auth.Session{}, err
	}
	profile.Email, err = auth.NormalizeEmail(profile.Email)
	if err != nil {
		return auth.Session{}, problem.New(422, "provider_email_missing", "Разрешите провайдеру передать почту.")
	}
	return u.signIn(ctx, guest, func(ctx context.Context) (auth.User, error) {
		return u.repo.ProviderUser(ctx, profile)
	})
}
