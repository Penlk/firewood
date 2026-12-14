package checkout

import (
	"bytes"
	"crypto/sha256"
	"math"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
)

func TestDeliveryCharge(t *testing.T) {
	free, paid := int64(0), int64(500)
	zero := int64(1000)
	for _, tc := range []struct {
		name            string
		zone            *catalog.DeliveryTariff
		expected, total *int64
		rejected        bool
	}{
		{"outside", nil, nil, nil, false},
		{"negotiable", &catalog.DeliveryTariff{}, nil, nil, false},
		{"free", &catalog.DeliveryTariff{Price: &free}, &free, &zero, false},
		{"free to negotiable", &catalog.DeliveryTariff{}, &free, nil, true},
		{"removed", nil, &paid, nil, true},
		{"negotiable to fixed", &catalog.DeliveryTariff{Price: &paid}, nil, nil, true},
	} {
		order := Order{DeliveryType: "delivery", Point: &catalog.Point{60, 30}, ExpectedDeliveryPrice: tc.expected}
		s, err := NewSnapshot(Cart{TotalPrice: 1000}, order, nil, nil, tc.zone)
		got := s.RU.TotalWithDelivery
		if (err != nil) != tc.rejected || (got == nil) != (tc.total == nil) || (got != nil && *got != *tc.total) {
			t.Errorf("%s: total=%v, error=%v", tc.name, got, err)
		}
	}
	order := Order{DeliveryType: "delivery", Point: &catalog.Point{60, 30}, ExpectedDeliveryPrice: &paid}
	zone := catalog.DeliveryTariff{Price: &paid}
	if _, err := NewSnapshot(Cart{TotalPrice: math.MaxInt64}, order, nil, nil, &zone); err == nil {
		t.Fatal("accepted overflow including delivery")
	}
}

func TestLegacyOrderFingerprint(t *testing.T) {
	order := Order{DeliveryType: "delivery", Address: "Street", ExpectedTotal: 100}
	const old = `{"Customer":{"name":"","email":""},"DeliveryType":"delivery",` +
		`"Address":"Street","PickupID":"","ExpectedTotal":100}`
	hash := sha256.Sum256([]byte(old))
	if !bytes.Equal(order.Fingerprint(), hash[:]) {
		t.Fatal("order without a point must match the previously stored request hash")
	}
	s, err := NewSnapshot(Cart{TotalPrice: 100}, order, nil, nil, nil)
	if err != nil || s.RU.TotalWithDelivery != nil || s.RU.Delivery.Zone != nil {
		t.Fatalf("unexpected legacy receipt: %+v, %v", s, err)
	}
}
