package catalog

import (
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type Category struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Pickup struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Address string `json:"address"`
}

type Image struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	StorageKey string `json:"-"`
}

type Product struct {
	ID          string  `json:"id"`
	CategoryID  string  `json:"category_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Price       int64   `json:"price"`
	Images      []Image `json:"images"`
}

type Page struct {
	Items  []Product `json:"items"`
	Total  int       `json:"total"`
	Limit  int       `json:"limit"`
	Offset int       `json:"offset"`
}

type Filter struct {
	CategoryID string
	Search     string
	Limit      int
	Offset     int
}

func (f Filter) Validate() error {
	if f.Limit < 1 || f.Limit > 100 || f.Offset < 0 {
		return problem.Invalid("Неверные параметры страницы.")
	}
	if f.CategoryID != "" && !validID(f.CategoryID) {
		return problem.Invalid("Некорректный UUID.")
	}
	if utf8.RuneCountInString(f.Search) > 200 || strings.ContainsRune(f.Search, 0) {
		return problem.Invalid("Проверьте данные запроса.")
	}
	return nil
}

type CategoryInput struct {
	Title       string  `json:"title"`
	Description *string `json:"description"`
}

func (c CategoryInput) Validate() error {
	if !validText(c.Title) || c.Description == nil || strings.ContainsRune(*c.Description, 0) {
		return problem.Invalid("Проверьте поля категории.")
	}
	return nil
}

type PickupInput struct {
	Title   string `json:"title"`
	Address string `json:"address"`
}

func (p PickupInput) Validate() error {
	if !validText(p.Title) || !validText(p.Address) {
		return problem.Invalid("Укажите название и адрес.")
	}
	return nil
}

type ProductInput struct {
	Title       string   `json:"title"`
	CategoryID  string   `json:"category_id"`
	Description *string  `json:"description"`
	Price       *int64   `json:"price"`
	ImageIDs    []string `json:"image_ids"`
}

func (p ProductInput) Validate() error {
	if !validID(p.CategoryID) || !validText(p.Title) || p.Price == nil || *p.Price < 0 ||
		p.Description == nil || strings.ContainsRune(*p.Description, 0) {
		return problem.Invalid("Укажите название, категорию и неотрицательную цену в копейках.")
	}
	if p.ImageIDs == nil {
		return problem.Invalid("Проверьте изображения товара.")
	}
	seen := make(map[string]bool, len(p.ImageIDs))
	for _, id := range p.ImageIDs {
		id = strings.ToLower(id)
		if !validID(id) || seen[id] {
			return problem.Invalid("Проверьте изображения товара.")
		}
		seen[id] = true
	}
	return nil
}

func validID(s string) bool { return len(s) == 36 && uuid.Validate(s) == nil }

func validText(s string) bool { return strings.TrimSpace(s) != "" && !strings.ContainsRune(s, 0) }
