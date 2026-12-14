package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
)

type testAuth struct{}

func (testAuth) Authenticate(_ context.Context, token string) (string, string, error) {
	if token != "admin" && token != "customer" {
		return "", "", auth.ErrUnauthorized
	}
	return "user", token, nil
}

func TestAccess(t *testing.T) {
	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(httpx.UserID(r)))
	}
	mux.HandleFunc("GET /api/v1/cart", handler)
	mux.HandleFunc("GET /api/v1/ws/catalog", handler)
	mux.HandleFunc("POST /api/v1/admin/products", handler)
	const shop = "https://shop.test"
	const other = "https://other.test"
	api := Access(mux, testAuth{}, []string{shop})
	for _, tc := range []struct {
		method, path, token, origin string
		want                        int
		user                        string
	}{
		{"GET", "cart", "", shop, 200, ""},
		{"GET", "cart", "expired", shop, 401, ""},
		{"GET", "cart", "customer", shop, 200, "user"},
		{"GET", "ws/catalog", "", other, 403, ""},
		{"POST", "admin/products", "", shop, 401, ""},
		{"POST", "admin/products", "customer", shop, 403, ""},
		{"POST", "admin/products", "admin", other, 403, ""},
		{"POST", "admin/products", "admin", shop, 200, "user"},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1/"+tc.path, nil)
		req.Header.Set("Origin", tc.origin)
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != tc.want || (rec.Code == 200 && rec.Body.String() != tc.user) {
			t.Errorf("%s %s: got %d, want %d with user %q", tc.method, tc.path, rec.Code, tc.want, tc.user)
		}
	}
}
