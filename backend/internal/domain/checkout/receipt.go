package checkout

import (
	"crypto/sha256"
	"encoding/json"
	"math"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type Contact struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Telegram string `json:"telegram,omitempty"`
}

type Order struct {
	Customer      Contact
	DeliveryType  string
	Address       string
	PickupID      string
	ExpectedTotal int64
	// Omitting the optional fields preserves idempotency hashes for orders from earlier clients.
	Point                 *catalog.Point `json:",omitempty"`
	ExpectedDeliveryPrice *int64         `json:",omitempty"`
}

func (o Order) Validate() error {
	email, err := mail.ParseAddress(o.Customer.Email)
	_, host, _ := strings.Cut(o.Customer.Email, "@")
	if err != nil || email.Address != o.Customer.Email || len(o.Customer.Email) > 254 || !strings.Contains(host, ".") ||
		strings.TrimSpace(o.Customer.Name) == "" || o.ExpectedTotal < 0 ||
		strings.ContainsAny(o.Customer.Name+o.Customer.Telegram+o.Address, "\x00") ||
		strings.ContainsAny(o.Customer.Telegram, "@ \n\t\r") {
		return problem.Invalid("Укажите имя, корректную почту и стоимость товаров.")
	}
	if o.Point != nil && (o.DeliveryType != "delivery" || !o.Point.Valid()) {
		return problem.Invalid("Проверьте координаты доставки.")
	}
	if price := o.ExpectedDeliveryPrice; price != nil && (o.Point == nil || *price < 0 || *price > catalog.MaxDeliveryPrice) {
		return problem.Invalid("Проверьте ожидаемую стоимость доставки.")
	}
	switch o.DeliveryType {
	case "delivery":
		if strings.TrimSpace(o.Address) != "" && o.PickupID == "" {
			return nil
		}
	case "pickup":
		if len(o.PickupID) == 36 && uuid.Validate(o.PickupID) == nil && o.Address == "" {
			return nil
		}
	}
	return problem.Invalid("Проверьте способ получения и адрес.")
}

func (o Order) Fingerprint() []byte {
	data, _ := json.Marshal(o)
	hash := sha256.Sum256(data)
	return hash[:]
}

type Pickup struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Address string `json:"address"`
}

type Delivery struct {
	Type           string                  `json:"type"`
	Address        string                  `json:"address,omitempty"`
	PickupLocation *Pickup                 `json:"pickup_location,omitempty"`
	Point          *catalog.Point          `json:"point,omitempty"`
	Zone           *catalog.DeliveryTariff `json:"zone,omitempty"`
}

type Receipt struct {
	ID                string    `json:"id"`
	CartID            string    `json:"cart_id"`
	Items             []Item    `json:"items"`
	TotalPrice        int64     `json:"total_price"`
	TotalWithDelivery *int64    `json:"total_with_delivery,omitempty"`
	Customer          Contact   `json:"customer"`
	Delivery          Delivery  `json:"delivery"`
	CreatedAt         time.Time `json:"created_at"`
}

type Snapshot struct {
	RU Receipt
	EN Receipt
}

func NewSnapshot(c Cart, order Order, ru, en *Pickup, zone *catalog.DeliveryTariff) (Snapshot, error) {
	receipt := Receipt{
		ID: uuid.NewString(), CartID: c.ID, TotalPrice: c.TotalPrice, Customer: order.Customer,
		Delivery: Delivery{
			Type: order.DeliveryType, Address: order.Address, PickupLocation: ru, Point: order.Point, Zone: zone,
		},
		CreatedAt: time.Now().UTC(),
	}
	var price *int64
	if zone != nil {
		price = zone.Price
	}
	expected := order.ExpectedDeliveryPrice
	if (price == nil) != (expected == nil) || (price != nil && *price != *expected) {
		return Snapshot{}, problem.New(409, "delivery_price_changed", "Тариф изменился. Уточните стоимость доставки.")
	}
	if price != nil {
		if *price < 0 || *price > math.MaxInt64-c.TotalPrice {
			return Snapshot{}, problem.Invalid("Проверьте стоимость заказа с доставкой.")
		}
		total := c.TotalPrice + *price
		receipt.TotalWithDelivery = &total
	}
	snapshot := Snapshot{RU: receipt, EN: receipt}
	snapshot.EN.Delivery.PickupLocation = en
	for _, row := range c.Items {
		snapshot.RU.Items = append(snapshot.RU.Items, row.Item)
		item := row.Item
		item.Title = row.TitleEN
		snapshot.EN.Items = append(snapshot.EN.Items, item)
	}
	return snapshot, nil
}

func (s Snapshot) Localize(lang string) Receipt {
	if lang == "en" {
		return s.EN
	}
	return s.RU
}
