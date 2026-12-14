package checkout

import (
	"math"
	"testing"
)

func TestNewCartRejectsOverflow(t *testing.T) {
	for _, items := range [][]CartItem{
		{{Item: Item{Quantity: 2, UnitPrice: math.MaxInt64}}},
		{{Item: Item{Quantity: 1, UnitPrice: math.MaxInt64}}, {Item: Item{Quantity: 1, UnitPrice: 1}}},
	} {
		if _, err := NewCart("id", items, "ru"); err == nil {
			t.Error("expected price overflow")
		}
	}
}

func TestCheckoutConflicts(t *testing.T) {
	if (Cart{}).Check(0) == nil {
		t.Error("empty cart accepted")
	}
	cart, err := NewCart("id", []CartItem{{Item: Item{Quantity: 2, UnitPrice: 100}, IsAvailable: true}}, "ru")
	if err != nil {
		t.Fatal(err)
	}
	if cart.Check(100) == nil {
		t.Error("stale total accepted")
	}
	if err := cart.Check(200); err != nil {
		t.Fatal(err)
	}
}
