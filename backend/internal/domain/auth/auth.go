package auth

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
	User        User      `json:"user"`
}

type OAuthStart struct {
	AuthorizationURL string    `json:"authorization_url"`
	State            string    `json:"state"`
	ExpiresAt        time.Time `json:"expires_at"`
}

type Exchange struct {
	Code        string `json:"code"`
	State       string `json:"state"`
	RedirectURI string `json:"redirect_uri"`
	DeviceID    string `json:"device_id,omitempty"`
}

type Identity struct {
	Provider string
	Subject  string
	Email    string
}

type Attempt struct {
	StateHash   []byte
	BrowserHash []byte
	Provider    string
	RedirectURI string
	Verifier    string
	ExpiresAt   time.Time
}

var (
	ErrUnauthorized = problem.New(401, "unauthorized", "Сессия недействительна.")
	ErrInvalidState = problem.New(400, "invalid_oauth_state", "Не удалось проверить вход. Начните заново.")
	ErrInvalidCode  = problem.New(400, "invalid_oauth_code", "Код входа недействителен. Начните заново.")
	ErrRateLimit    = problem.New(429, "too_many_requests", "Слишком много попыток. Попробуйте через минуту.")
)

func NormalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(email)
	_, domain, _ := strings.Cut(email, "@")
	if err != nil || address.Address != email || len(email) > 254 || !strings.Contains(domain, ".") {
		return "", problem.Invalid("Укажите корректную почту.")
	}
	return email, nil
}

func (c Credentials) Validate(register bool) (string, error) {
	n := utf8.RuneCountInString(c.Password)
	if register && (n < 8 || n > 128) {
		return "", problem.Invalid("Пароль должен содержать от 8 до 128 символов.")
	}
	if n == 0 || n > 128 {
		return "", problem.Invalid("Укажите пароль.")
	}
	return NormalizeEmail(c.Email)
}
