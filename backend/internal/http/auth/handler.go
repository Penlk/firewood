package auth

import (
	"errors"
	"net"
	"net/http"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
	usecase "github.com/Penlk/firewood/backend/internal/usecase/auth"
)

const (
	guestCookie = "firewood_cart"
	oauthCookie = "firewood_oauth"
)

type Handler struct {
	uc     *usecase.UseCase
	secure bool
}

func New(uc *usecase.UseCase, secureCookie bool) *Handler {
	return &Handler{uc: uc, secure: secureCookie}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", h.credentials)
	mux.HandleFunc("POST /api/v1/auth/login", h.credentials)
	mux.HandleFunc("GET /api/v1/auth/me", h.me)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)
	mux.HandleFunc("POST /api/v1/auth/oauth/{provider}/start", h.start)
	mux.HandleFunc("POST /api/v1/auth/oauth/{provider}/exchange", h.exchange)
}

func (h *Handler) cookie(w http.ResponseWriter, name, value string, maxAge int) {
	path := "/api/v1"
	if name == oauthCookie {
		path += "/auth/oauth"
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func cookie(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}

func writeError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrRateLimit) {
		w.Header().Set("Retry-After", "60")
	}
	httpx.Error(w, err)
}

func (h *Handler) credentials(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input auth.Credentials
	if err := httpx.Decode(r, &input); err != nil {
		httpx.Error(w, err)
		return
	}
	guest := cookie(r, guestCookie)
	action, status := h.uc.Login, http.StatusOK
	if r.URL.Path == "/api/v1/auth/register" {
		action, status = h.uc.Register, http.StatusCreated
	}
	session, err := action(r.Context(), input, guest)
	if err != nil {
		writeError(w, err)
		return
	}
	if guest != "" {
		h.cookie(w, guestCookie, "", -1)
	}
	httpx.JSON(w, status, session)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.uc.Me(r.Context(), httpx.Bearer(r))
	if err != nil {
		httpx.Error(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.uc.Logout(r.Context(), httpx.Bearer(r)); err != nil {
		httpx.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input struct {
		RedirectURI string `json:"redirect_uri"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		httpx.Error(w, err)
		return
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	start, browser, err := h.uc.Start(r.Context(), r.PathValue("provider"), input.RedirectURI, address)
	if err != nil {
		writeError(w, err)
		return
	}
	h.cookie(w, oauthCookie, browser, 600)
	httpx.JSON(w, http.StatusOK, start)
}

func (h *Handler) exchange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input auth.Exchange
	if err := httpx.Decode(r, &input); err != nil {
		httpx.Error(w, err)
		return
	}
	guest := cookie(r, guestCookie)
	session, err := h.uc.Exchange(r.Context(), r.PathValue("provider"), input, cookie(r, oauthCookie), guest)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	h.cookie(w, oauthCookie, "", -1)
	if guest != "" {
		h.cookie(w, guestCookie, "", -1)
	}
	httpx.JSON(w, http.StatusOK, session)
}
