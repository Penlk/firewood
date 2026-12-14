package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/Penlk/firewood/backend/internal/domain/auth"
	cart "github.com/Penlk/firewood/backend/internal/domain/checkout"
	transport "github.com/Penlk/firewood/backend/internal/http/auth"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	repo "github.com/Penlk/firewood/backend/internal/repository/auth"
	cartrepo "github.com/Penlk/firewood/backend/internal/repository/checkout"
	"github.com/Penlk/firewood/backend/internal/testdb"
	"github.com/Penlk/firewood/backend/internal/usecase/auth"
	"github.com/Penlk/firewood/backend/internal/usecase/checkout"
)

type provider struct{}

func (provider) AuthorizationURL(_, _, _, _ string) (string, error) {
	return "https://provider.test/authorize", nil
}

func (provider) Exchange(context.Context, string, domain.Exchange, string) (domain.Identity, error) {
	return domain.Identity{Provider: "yandex", Subject: "42", Email: "oauth@example.test"}, nil
}

func TestAccountAndSession(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()
	tx := postgres.NewManager(pool)
	checkout := checkout.New(cartrepo.New(pool), tx, nil)
	service := auth.New(repo.New(pool), tx, checkout, provider{}, []string{"https://shop.test"})
	mux := http.NewServeMux()
	transport.New(service, true).Register(mux)
	request := func(path, body string, cookie *http.Cookie, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodPost
		if path == "me" {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, "/api/v1/auth/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != want || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: expected %d and no-store, got %d", path, want, response.Code)
		}
		return response
	}

	_, guest, err := checkout.Cart(ctx, cart.Owner{}, "ru")
	if err != nil {
		t.Fatal(err)
	}
	product := "00000000-0000-4000-8000-000000000201"
	if _, err := checkout.Put(ctx, cart.Owner{GuestToken: guest}, product, 2, "ru"); err != nil {
		t.Fatal(err)
	}
	const input = `{"email":" Test@Example.test ","password":"p@ssword "}`
	request("register", `{"email":"test@example.test","password":"p@ssword ","role":"admin"}`, nil, "", 400)
	created := request("register", input, &http.Cookie{Name: "firewood_cart", Value: guest}, "", 201)
	var session domain.Session
	if err := json.Unmarshal(created.Body.Bytes(), &session); err != nil || session.User.Role != "customer" ||
		session.User.Email != "test@example.test" || session.AccessToken == "" || strings.Contains(created.Body.String(), "password") {
		t.Fatal("invalid public session")
	}
	merged, _, err := checkout.Cart(ctx, cart.Owner{UserID: session.User.ID}, "ru")
	if err != nil || len(merged.Items) != 1 || merged.Items[0].Quantity != 2 {
		t.Fatal("guest cart not merged")
	}
	request("register", input, nil, "", 409)
	request("me", "", nil, session.AccessToken, 200)
	request("logout", "", nil, session.AccessToken, 204)
	request("me", "", nil, session.AccessToken, 401)
	request("login", input, nil, "", 200)
	for range 4 {
		request("login", strings.Replace(input, "p@ssword ", "wrong", 1), nil, "", 401)
	}
	if request("login", input, nil, "", 429).Header().Get("Retry-After") == "" {
		t.Fatal("rate limit missing Retry-After")
	}

	const callback = "https://shop.test/auth/callback/yandex"
	start := request("oauth/yandex/start", `{"redirect_uri":"`+callback+`"}`, nil, "", 200)
	var attempt domain.OAuthStart
	if err := json.Unmarshal(start.Body.Bytes(), &attempt); err != nil {
		t.Fatal(err)
	}
	cookie := start.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("invalid OAuth cookie")
	}
	body := `{"code":"code","state":"` + attempt.State + `","redirect_uri":"` + callback + `"}`
	other := &http.Cookie{Name: cookie.Name, Value: strings.Repeat("X", len(cookie.Value))}
	request("oauth/yandex/exchange", body, other, "", 400)
	request("oauth/yandex/exchange", body, cookie, "", 200)
	request("oauth/yandex/exchange", body, cookie, "", 400)
}
