package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
)

type authenticator interface {
	Authenticate(context.Context, string) (string, string, error)
}

func Access(mux *http.ServeMux, auth authenticator, origins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, pattern := mux.Handler(r)
		_, path, _ := strings.Cut(pattern, " ")
		socket := path == "/api/v1/ws/catalog"
		if socket || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(origins, origin) {
				httpx.Error(w, problem.New(403, "forbidden", "Недопустимый источник запроса."))
				return
			}
		}
		if !socket {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			r = r.WithContext(ctx)
		}
		admin := strings.HasPrefix(path, "/api/v1/admin/")
		private := strings.HasPrefix(path, "/api/v1/cart") || strings.HasPrefix(path, "/api/v1/receipts")
		if private || admin || strings.HasPrefix(path, "/api/v1/auth/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if admin || (private && len(r.Header.Values("Authorization")) > 0) {
			id, role, err := auth.Authenticate(r.Context(), httpx.Bearer(r))
			if err != nil {
				httpx.Error(w, err)
				return
			}
			if admin && role != "admin" {
				httpx.Error(w, problem.New(403, "forbidden", "Для этого действия нужны права администратора."))
				return
			}
			r = httpx.WithUser(r, id)
		}
		if private || strings.HasPrefix(path, "/api/v1/") && !socket && !strings.Contains(path, "/images") &&
			!strings.Contains(path, "/media/") && !strings.Contains(path, "/auth/") && r.Method != http.MethodDelete {
			w.Header().Set("Content-Language", httpx.Language(r))
			w.Header().Add("Vary", "Accept-Language")
		}
		mux.ServeHTTP(w, r)
	})
}
