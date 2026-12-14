package problem

import "fmt"

type Problem struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
}

func (p *Problem) Error() string { return fmt.Sprintf("%s (%d)", p.Code, p.Status) }

func New(status int, code, title string) error {
	return &Problem{Type: "about:blank", Status: status, Code: code, Title: title}
}

func Invalid(title string) error { return New(400, "validation_error", title) }
func NotFound() error            { return New(404, "not_found", "Объект не найден.") }
