package oauth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type Client struct {
	http *http.Client
	ids  map[string]string
}

func New(yandexID, vkID string) *Client {
	return &Client{
		http: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		ids: map[string]string{"yandex": yandexID, "vk": vkID},
	}
}

func (c *Client) AuthorizationURL(provider, redirect, state, challenge string) (string, error) {
	if c.ids[provider] == "" {
		return "", problem.New(503, "oauth_not_configured", "Вход через этого провайдера не настроен.")
	}
	endpoint, scope := "https://oauth.yandex.ru/authorize", "login:email"
	if provider == "vk" {
		endpoint, scope = "https://id.vk.com/authorize", "email"
	}
	values := url.Values{
		"client_id": {c.ids[provider]}, "response_type": {"code"}, "scope": {scope},
		"redirect_uri": {redirect}, "state": {state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	return endpoint + "?" + values.Encode(), nil
}

var unavailable = problem.New(502, "oauth_provider_unavailable", "Провайдер не подтвердил вход. Попробуйте ещё раз.")

func (c *Client) request(ctx context.Context, endpoint string, form url.Values, token string, dst any) error {
	method := http.MethodPost
	if form == nil {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return unavailable
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if token != "" {
		req.Header.Set("Authorization", "OAuth "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return auth.ErrInvalidCode
	}
	if resp.StatusCode != http.StatusOK {
		return unavailable
	}
	const maxBytes = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(data) > maxBytes || json.Unmarshal(data, dst) != nil {
		return unavailable
	}
	return nil
}

func (c *Client) Exchange(ctx context.Context, provider string, input auth.Exchange, verifier string) (auth.Identity, error) {
	clientID := c.ids[provider]
	if clientID == "" {
		return auth.Identity{}, unavailable
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {input.Code}, "code_verifier": {verifier},
	}
	endpoint := "https://oauth.yandex.ru/token"
	if provider == "vk" {
		endpoint = "https://id.vk.com/oauth2/auth"
		form.Set("redirect_uri", input.RedirectURI)
		form.Set("device_id", input.DeviceID)
		form.Set("state", input.State)
	}
	var token struct {
		AccessToken string      `json:"access_token"`
		UserID      json.Number `json:"user_id"`
		State       string      `json:"state"`
	}
	if err := c.request(ctx, endpoint, form, "", &token); err != nil {
		return auth.Identity{}, err
	}
	if token.AccessToken == "" || (token.State != "" && token.State != input.State) {
		return auth.Identity{}, auth.ErrInvalidCode
	}
	if provider == "vk" {
		return c.vkProfile(ctx, token.AccessToken, token.UserID.String())
	}
	return c.yandexProfile(ctx, token.AccessToken)
}

func (c *Client) yandexProfile(ctx context.Context, token string) (auth.Identity, error) {
	var profile struct {
		ID       string `json:"id"`
		ClientID string `json:"client_id"`
		Email    string `json:"default_email"`
	}
	if err := c.request(ctx, "https://login.yandex.ru/info", nil, token, &profile); err != nil {
		return auth.Identity{}, err
	}
	if profile.ID == "" || len(profile.ID) > 128 || profile.ClientID != c.ids["yandex"] {
		return auth.Identity{}, unavailable
	}
	return auth.Identity{Provider: "yandex", Subject: profile.ID, Email: profile.Email}, nil
}

func (c *Client) vkProfile(ctx context.Context, token, userID string) (auth.Identity, error) {
	var profile struct {
		User struct {
			ID    json.Number `json:"user_id"`
			Email string      `json:"email"`
		} `json:"user"`
	}
	form := url.Values{"client_id": {c.ids["vk"]}, "access_token": {token}}
	if err := c.request(ctx, "https://id.vk.com/oauth2/user_info", form, "", &profile); err != nil {
		return auth.Identity{}, err
	}
	if userID == "" || profile.User.ID.String() != userID {
		return auth.Identity{}, unavailable
	}
	return auth.Identity{Provider: "vk", Subject: userID, Email: profile.User.Email}, nil
}
