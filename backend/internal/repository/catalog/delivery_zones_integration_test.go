package catalog

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/testdb"
)

func TestIndependentZoneMigration(t *testing.T) {
	old := `[
		[[60.012345,30.123456],[60,30.5],[60.5,30.5],[60.5,30]],
		[[59.8,29.8],[60.7,29.8],[60.7,30.7],[59.8,30.7]],
		[[59,29],[59,31],[61,31],[61,29]] ]`
	for _, tc := range []struct {
		name       string
		boundaries *string
	}{{"original radii", nil}, {"manually edited", &old}} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testdb.Empty(t)
			ctx := t.Context()
			migrate := func(filename string) {
				t.Helper()
				sql, err := os.ReadFile("../../../migrations/" + filename)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := pool.Exec(ctx, string(sql)); err != nil {
					t.Fatal(err)
				}
			}
			migrate("00006_delivery_zones.sql")
			notes := []string{"бесплатно", "по выходным", "по согласованию"}
			_, err := pool.Exec(ctx, "INSERT INTO delivery_zones (boundaries, notes) VALUES ($1, $2)", tc.boundaries, notes)
			if err != nil {
				t.Fatal(err)
			}
			migrate("00007_independent_delivery_zones.sql")
			got, err := New(pool).DeliveryZones(ctx)
			if err != nil || len(got.Zones) != 3 || got.Validate() != nil {
				t.Fatalf("invalid migrated map: %+v, error: %v", got, err)
			}
			var expected []domain.Boundary
			if tc.boundaries != nil {
				if err := json.Unmarshal([]byte(old), &expected); err != nil {
					t.Fatal(err)
				}
			}
			for i, zone := range got.Zones {
				if zone.Description != notes[i] || zone.Price != nil {
					t.Fatalf("zone %d lost notes or gained price: %+v", i, zone)
				}
				if expected != nil && !reflect.DeepEqual(zone.Boundary, expected[i]) {
					t.Fatalf("zone %d changed boundary", i)
				}
				if expected == nil && len(zone.Boundary) != 64 {
					t.Fatalf("zone %d did not preserve the initial radius", i)
				}
			}
		})
	}
}
