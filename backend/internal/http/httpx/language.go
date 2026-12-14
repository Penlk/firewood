package httpx

import (
	"net/http"
	"strconv"
	"strings"
)

func Language(r *http.Request) string {
	chosen, best := "ru", 0.0
	for _, item := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, params, _ := strings.Cut(strings.ToLower(strings.TrimSpace(item)), ";")
		lang, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
		if lang == "*" {
			lang = "ru"
		}
		if lang != "ru" && lang != "en" {
			continue
		}
		q := 1.0
		if params != "" {
			key, value, _ := strings.Cut(strings.TrimSpace(params), "=")
			if key != "q" {
				continue
			}
			v, err := strconv.ParseFloat(value, 64)
			if err != nil || v > 1 {
				continue
			}
			q = v
		}
		if q > best {
			best = q
			chosen = lang
		}
	}
	return chosen
}
