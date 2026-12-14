package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

// Point is a latitude/longitude pair in degrees. Boundaries close implicitly.
type Point [2]float64
type Boundary []Point

func (p Point) Valid() bool {
	return math.Abs(p[0]) <= 90 && math.Abs(p[1]) <= 180
}

const MaxDeliveryPrice = 1_000_000_000

type DeliveryZones struct {
	Zones []DeliveryZone `json:"zones"`
}

type DeliveryZone struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Color       string   `json:"color"`
	Price       *int64   `json:"price"`
	Description string   `json:"description"`
	Boundary    Boundary `json:"boundary"`
}

var zoneColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// DeliveryTariff is the part of a zone needed for a quote or a receipt, without the polygon.
type DeliveryTariff struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Price       *int64 `json:"price"`
	Description string `json:"description"`
}

// TariffAt follows the map's priority order, including for points on shared edges.
func (z DeliveryZones) TariffAt(point Point) *DeliveryTariff {
	for _, zone := range z.Zones {
		if zone.Boundary.contains(point) {
			return &DeliveryTariff{
				ID: zone.ID, Name: zone.Name, Color: zone.Color, Price: zone.Price, Description: zone.Description,
			}
		}
	}
	return nil
}

func (ring Boundary) contains(p Point) bool {
	inside := false
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		if side(a, b, p) == 0 && between(a, b, p) {
			return true
		}
		// Count crossings of an eastward ray, counting a shared vertex only once.
		if (a[0] > p[0]) != (b[0] > p[0]) && p[1] < a[1]+(b[1]-a[1])*(p[0]-a[0])/(b[0]-a[0]) {
			inside = !inside
		}
	}
	return inside
}

// The standard decoder for [2]float64 silently truncates extra values and fills missing ones with zero.
func (p *Point) UnmarshalJSON(data []byte) error {
	var coordinates []*float64
	if err := json.Unmarshal(data, &coordinates); err != nil {
		return err
	}
	if len(coordinates) != 2 || coordinates[0] == nil || coordinates[1] == nil {
		return errors.New("expected [latitude, longitude]")
	}
	*p = Point{*coordinates[0], *coordinates[1]}
	return nil
}

// A null price and an empty description are valid, but both fields must be present.
func (zone *DeliveryZone) UnmarshalJSON(data []byte) error {
	type fields DeliveryZone
	var input struct {
		fields
		Price       json.RawMessage `json:"price"`
		Description *string         `json:"description"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	if input.Description == nil || input.Price == nil {
		return errors.New("missing delivery price or description")
	}
	if err := json.Unmarshal(input.Price, &input.fields.Price); err != nil {
		return err
	}
	*zone = DeliveryZone(input.fields)
	zone.Description = *input.Description
	return nil
}

func (z DeliveryZones) Validate() error {
	if z.Zones == nil || len(z.Zones) > 50 {
		return problem.Invalid("Передайте список из не более чем 50 зон доставки.")
	}
	seen := make(map[string]bool, len(z.Zones))
	for _, zone := range z.Zones {
		if !validID(zone.ID) || zone.ID != strings.ToLower(zone.ID) || seen[zone.ID] {
			return problem.Invalid("У каждой зоны должен быть уникальный UUID в нижнем регистре.")
		}
		seen[zone.ID] = true
		if !validText(zone.Name) || utf8.RuneCountInString(zone.Name) > 80 {
			return problem.Invalid("Укажите название зоны длиной до 80 символов.")
		}
		if !zoneColor.MatchString(zone.Color) {
			return problem.Invalid("Укажите цвет зоны в формате #RRGGBB.")
		}
		if zone.Price != nil && (*zone.Price < 0 || *zone.Price > MaxDeliveryPrice) {
			return problem.Invalid("Укажите стоимость доставки от 0 до 1 000 000 000 копеек или оставьте её пустой.")
		}
		if utf8.RuneCountInString(zone.Description) > 250 || strings.ContainsRune(zone.Description, 0) {
			return problem.Invalid("Проверьте описание зоны доставки. Максимальная длина — 250 символов.")
		}
		if !zone.Boundary.simple() {
			return problem.Invalid("В каждой границе должно быть от 3 до 256 точек без самопересечений.")
		}
	}
	return nil
}

const epsilon = 1e-10

func side(a, b, p Point) int {
	cross := (b[1]-a[1])*(p[0]-a[0]) - (b[0]-a[0])*(p[1]-a[1])
	if math.Abs(cross) <= epsilon {
		return 0
	}
	if cross < 0 {
		return -1
	}
	return 1
}

func between(a, b, p Point) bool {
	return min(a[0], b[0])-epsilon <= p[0] && p[0] <= max(a[0], b[0])+epsilon &&
		min(a[1], b[1])-epsilon <= p[1] && p[1] <= max(a[1], b[1])+epsilon
}

func intersects(a, b, c, d Point) bool {
	ac, ad := side(a, b, c), side(a, b, d)
	ca, cb := side(c, d, a), side(c, d, b)
	return ac*ad < 0 && ca*cb < 0 ||
		ac == 0 && between(a, b, c) || ad == 0 && between(a, b, d) ||
		ca == 0 && between(c, d, a) || cb == 0 && between(c, d, b)
}

func (ring Boundary) simple() bool {
	n := len(ring)
	if n < 3 || n > 256 {
		return false
	}
	for i, a := range ring {
		if !a.Valid() {
			return false
		}
		b, c := ring[(i+1)%n], ring[(i+2)%n]
		// Adjacent segments may share one endpoint but must not double back.
		if a == b || side(a, b, c) == 0 && (between(a, b, c) || between(b, c, a)) {
			return false
		}
		for j := i + 2; j < n; j++ {
			if (j+1)%n != i && intersects(a, b, ring[j], ring[(j+1)%n]) {
				return false
			}
		}
	}
	return true
}
