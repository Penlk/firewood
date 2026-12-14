package oauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func response(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestServerSideExchange(t *testing.T) {
	for _, provider := range []string{"yandex", "vk"} {
		t.Run(provider, func(t *testing.T) {
			client := New("app1", "app2")
			redirect := "https://shop.test/auth/callback/" + provider
			target, err := client.AuthorizationURL(provider, redirect, "state", "challenge")
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(target)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != "challenge" ||
				q.Get("state") != "state" || q.Get("redirect_uri") != redirect || q.Has("code_verifier") {
				t.Fatal("invalid OAuth authorization parameters")
			}
			client.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if err := r.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if r.URL.RawQuery != "" {
					t.Fatal("unexpected data in request URL")
				}
				switch r.URL.String() {
				case "https://oauth.yandex.ru/token", "https://id.vk.com/oauth2/auth":
					if r.PostForm.Get("code_verifier") != "verifier" || r.PostForm.Get("code") != "code" ||
						r.PostForm.Get("client_id") != q.Get("client_id") || r.PostForm.Has("client_secret") {
						t.Fatal("invalid code exchange parameters")
					}
					if provider == "vk" && (r.PostForm.Get("device_id") != "device" || r.PostForm.Get("state") != "state") {
						t.Fatal("missing VK parameters")
					}
					return response(`{"access_token":"fake","user_id":42}`)
				case "https://login.yandex.ru/info":
					if r.Header.Get("Authorization") != "OAuth fake" {
						t.Fatal("profile request must use OAuth")
					}
					return response(`{"id":"42","client_id":"app1","default_email":"buyer@example.test"}`)
				case "https://id.vk.com/oauth2/user_info":
					if r.PostForm.Get("access_token") != "fake" || r.PostForm.Get("client_id") != "app2" {
						t.Fatal("invalid VK profile request")
					}
					return response(`{"user":{"user_id":"42","email":"buyer@example.test"}}`)
				default:
					t.Fatal("unexpected request destination")
					return nil, errors.New("unexpected request")
				}
			})
			input := auth.Exchange{Code: "code", State: "state", RedirectURI: redirect, DeviceID: "device"}
			profile, err := client.Exchange(context.Background(), provider, input, "verifier")
			if err != nil || profile.Provider != provider || profile.Email != "buyer@example.test" || profile.Subject != "42" {
				t.Fatalf("profile mismatch: %v", err)
			}
		})
	}
}

func TestProviderMismatch(t *testing.T) {
	client := New("app", "vk")
	client.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "oauth.yandex.ru" {
			return response(`{"access_token":"fake"}`)
		}
		return response(`{"id":"123","client_id":"wrong-app","default_email":"buyer@example.test"}`)
	})
	if _, err := client.Exchange(context.Background(), "yandex", auth.Exchange{}, "verifier"); err == nil {
		t.Fatal("accepted a Yandex identity for another application")
	}
}
