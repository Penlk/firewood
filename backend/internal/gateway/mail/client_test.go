package mail

import (
	"strings"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/checkout"
)

func TestDeliveryReceiptMessage(t *testing.T) {
	price, total := int64(125050), int64(545050)
	zone := &catalog.DeliveryTariff{Name: "Север", Price: &price}
	r := checkout.Receipt{
		TotalPrice: 420000, TotalWithDelivery: &total,
		Delivery: checkout.Delivery{Type: "delivery", Address: "Street", Point: &catalog.Point{60, 30}, Zone: zone},
	}
	text := message("from@example.com", r)
	for _, part := range []string{"4200,00 ₽", "Север", "1250,50 ₽", "5450,50 ₽"} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in receipt", part)
		}
	}
	zone.Price = nil
	r.TotalWithDelivery = nil
	if text := message("from@example.com", r); !strings.Contains(text, "по договорённости") || strings.Contains(text, "Итого") {
		t.Fatal("negotiable delivery shown as a fixed price")
	}
	r.Delivery.Zone = nil
	if text := message("from@example.com", r); !strings.Contains(text, "вне зон") {
		t.Fatal("missing out-of-zone notice")
	}
}
