package catalog

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestDeliveryZones(t *testing.T) {
	area := Boundary{{45, 50}, {45, 51}, {46, 51}, {46, 50}}
	zone := DeliveryZone{ID: "eb400042-dfca-4141-80bf-000d08705fc5", Name: "Юг", Color: "#AbC123", Boundary: area}
	for _, tc := range []struct {
		name  string
		ring  Boundary
		valid bool
	}{
		{"separate", Boundary{{47, 53}, {47, 54}, {48, 54}}, true},
		{"nested", Boundary{{45.2, 50.2}, {45.8, 50.2}, {45.8, 50.8}}, true},
		{"touching", Boundary{{45, 50}, {45, 51}, {44, 51}}, true},
		{"overlap", Boundary{{44.5, 50.4}, {45.5, 50.2}, {45.5, 51.8}}, true},
		{"coincident", area, true},
		{"self crossing", Boundary{area[0], area[2], area[1], area[3]}, false},
		{"closed", append(area, area[0]), false},
		{"backtrack", Boundary{area[0], area[1], {45, 50.2}, area[2], area[3]}, false},
		{"latitude", Boundary{{59, 29}, {59, 31}, {91, 31}, {61, 29}}, false},
		{"longitude", Boundary{{59, 29}, {59, 181}, {61, 31}, {61, 29}}, false},
	} {
		other := zone
		other.ID = "80b6926a-5e1c-4cc7-8715-df6de33d1c9d"
		other.Boundary = tc.ring
		if err := (DeliveryZones{Zones: []DeliveryZone{zone, other}}).Validate(); (err == nil) != tc.valid {
			t.Errorf("%s: valid=%t, error=%v", tc.name, tc.valid, err)
		}
	}
}

func TestTariffAt(t *testing.T) {
	// A concave zone and a second one overlapping its eastern edge.
	free, paid := int64(0), int64(15000)
	west := DeliveryZone{Name: "Запад", Price: &free, Boundary: Boundary{
		{60, 30}, {60, 32}, {61, 32}, {61, 31}, {62, 31}, {62, 30},
	}}
	east := DeliveryZone{Name: "Восток", Price: &paid, Boundary: Boundary{{60, 31}, {62, 31}, {62, 33}, {60, 33}}}
	zones := DeliveryZones{Zones: []DeliveryZone{west, east}}
	for point, expected := range map[Point]string{
		{60.5, 30.5}: "Запад", {60.5, 31.5}: "Запад", {61.5, 31.5}: "Восток",
		{61, 31}: "Запад", {61.5, 31}: "Запад", {62, 33}: "Восток", {61.8, 33}: "Восток",
	} {
		if got := zones.TariffAt(point); got == nil || got.Name != expected {
			t.Errorf("at %v got %+v, want %s", point, got, expected)
		}
	}
	if zones.TariffAt(Point{63, 30}) != nil || (DeliveryZones{}).TariffAt(Point{60, 30}) != nil {
		t.Fatal("found a tariff outside all zones")
	}
	zones.Zones[0], zones.Zones[1] = east, west
	if got := zones.TariffAt(Point{60.5, 31.5}); got == nil || got.Price == nil || *got.Price != paid {
		t.Fatalf("reordered zones: %+v", got)
	}
}

func TestDeliveryZoneFields(t *testing.T) {
	price := int64(1_000_000_000)
	zone := DeliveryZone{
		ID: "eb400042-dfca-4141-80bf-000d08705fc5", Name: strings.Repeat("я", 80), Color: "#AbC123",
		Description: strings.Repeat("я", 250), Price: &price, Boundary: Boundary{{0, 0}, {0, 1}, {1, 0}},
	}
	if err := (DeliveryZones{Zones: []DeliveryZone{zone}}).Validate(); err != nil {
		t.Fatal(err)
	}
	for name, modify := range map[string]func(*DeliveryZone){
		"uppercase UUID":     func(z *DeliveryZone) { z.ID = strings.ToUpper(z.ID) },
		"invalid UUID":       func(z *DeliveryZone) { z.ID = "a" },
		"no name":            func(z *DeliveryZone) { z.Name = "  " },
		"long name":          func(z *DeliveryZone) { z.Name += "я" },
		"long description":   func(z *DeliveryZone) { z.Description += "я" },
		"NUL in description": func(z *DeliveryZone) { z.Description = "\x00" },
		"invalid color":      func(z *DeliveryZone) { z.Color = "#abc" },
		"negative price":     func(z *DeliveryZone) { p := int64(-1); z.Price = &p },
		"price above limit":  func(z *DeliveryZone) { p := price + 1; z.Price = &p },
	} {
		invalid := zone
		modify(&invalid)
		if (DeliveryZones{Zones: []DeliveryZone{invalid}}).Validate() == nil {
			t.Errorf("accepted %s", name)
		}
	}
	zones := DeliveryZones{Zones: []DeliveryZone{zone, zone}}
	if zones.Validate() == nil {
		t.Error("accepted duplicate zone IDs")
	}
	zones.Zones = make([]DeliveryZone, 51)
	for i := range zones.Zones {
		zones.Zones[i] = zone
		zones.Zones[i].ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
	}
	if zones.Validate() == nil {
		t.Error("accepted 51 zones")
	}
	zones.Zones = zones.Zones[:50]
	if err := zones.Validate(); err != nil {
		t.Errorf("50 zones rejected: %v", err)
	}
}

func TestBoundaryVertexLimits(t *testing.T) {
	for _, n := range []int{2, 3, 256, 257} {
		ring := make(Boundary, n)
		for i := range ring {
			angle := 2 * math.Pi * float64(i) / float64(n)
			ring[i] = Point{60.218955 + math.Cos(angle), 30.283807 + math.Sin(angle)}
		}
		if ring.simple() != (n >= 3 && n <= 256) {
			t.Errorf("unexpected validation for %d vertices", n)
		}
	}
}

func TestPointRejectsMalformedCoordinates(t *testing.T) {
	for _, raw := range []string{"[60]", "[60,30,0]", "[null,30]", "[60,null]", "null", `["60",30]`} {
		var point Point
		if err := json.Unmarshal([]byte(raw), &point); err == nil {
			t.Errorf("accepted %s as %v", raw, point)
		}
	}
}
