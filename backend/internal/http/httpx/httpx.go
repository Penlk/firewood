package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/google/uuid"
)

func JSON(w http.ResponseWriter, status int, value any) {
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func Error(w http.ResponseWriter, err error) {
	var p *problem.Problem
	if !errors.As(err, &p) {
		slog.Error("request failed", "error_type", fmt.Sprintf("%T", err))
		p = &problem.Problem{Type: "about:blank", Status: 500, Code: "internal_error", Title: "Внутренняя ошибка сервера. Попробуйте позже."}
	}
	if p.Status == 401 {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func Decode(r *http.Request, dst any) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return problem.New(415, "unsupported_media_type", "Для запроса нужен JSON.")
	}
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return problem.Invalid("Не удалось прочитать тело запроса.")
	}
	if len(body) > limit {
		return problem.New(413, "payload_too_large", "Запрос слишком большой.")
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' || !utf8.Valid(body) || !json.Valid(body) {
		return problem.Invalid("Проверьте данные запроса.")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return problem.Invalid("Проверьте данные запроса.")
	}
	return nil
}

func UUID(value string) bool { return len(value) == 36 && uuid.Validate(value) == nil }

type userKey struct{}

func WithUser(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userKey{}, id))
}
func UserID(r *http.Request) string {
	id, _ := r.Context().Value(userKey{}).(string)
	return id
}

func Bearer(r *http.Request) string {
	if len(r.Header.Values("Authorization")) != 1 {
		return ""
	}
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}
