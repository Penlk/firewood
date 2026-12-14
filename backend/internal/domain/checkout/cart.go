package checkout

import (
	"math"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type Owner struct {
	UserID     string
	GuestToken string
}

type Item struct {
	ProductID string `json:"product_id"`
	Title     string `json:"title"`
	Quantity  int64  `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

type CartItem struct {
	Item
	IsAvailable bool   `json:"is_available"`
	TitleEN     string `json:"-"`
}

type Cart struct {
	ID         string     `json:"id"`
	Items      []CartItem `json:"items"`
	TotalPrice int64      `json:"total_price"`
}

func NewCart(id string, items []CartItem, lang string) (Cart, error) {
	if items == nil {
		items = []CartItem{}
	}
	cart := Cart{ID: id, Items: items}
	for i := range items {
		item := &items[i]
		if item.Quantity < 1 || item.UnitPrice < 0 || item.UnitPrice > (math.MaxInt64-cart.TotalPrice)/item.Quantity {
			return Cart{}, problem.Invalid("Проверьте количество и стоимость товаров.")
		}
		if lang == "en" {
			item.Title = item.TitleEN
		}
		item.Subtotal = item.Quantity * item.UnitPrice
		cart.TotalPrice += item.Subtotal
	}
	return cart, nil
}

func (c Cart) Check(expected int64) error {
	if len(c.Items) == 0 {
		return problem.New(409, "empty_cart", "Корзина пуста.")
	}
	for _, item := range c.Items {
		if !item.IsAvailable {
			return problem.New(409, "product_unavailable", "Удалите недоступные товары.")
		}
	}
	if c.TotalPrice != expected {
		return problem.New(409, "cart_price_changed", "Цена изменилась. Обновите корзину.")
	}
	return nil
}
