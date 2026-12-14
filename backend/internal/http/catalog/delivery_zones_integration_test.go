package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	transport "github.com/Penlk/firewood/backend/internal/http/catalog"
	"github.com/Penlk/firewood/backend/internal/http/middleware"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	repo "github.com/Penlk/firewood/backend/internal/repository/catalog"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/testdb"
	service "github.com/Penlk/firewood/backend/internal/usecase/catalog"
)

type testAccounts struct{}

func (testAccounts) Authenticate(_ context.Context, token string) (string, string, error) {
	if token == "admin" || token == "customer" {
		return "user", token, nil
	}
	return "", "", auth.ErrUnauthorized
}

func TestDeliveryZonesPostgres(t *testing.T) {
	pool := testdb.New(t)
	mux := http.NewServeMux()
	transport.New(service.New(repo.New(pool), postgres.NewManager(pool), files{}, outbox.New(pool))).Register(mux)
	api := middleware.Access(mux, testAccounts{}, nil)
	call := func(method, role, body string, want int, expected string) []byte {
		t.Helper()
		path := "/api/v1/delivery-zones"
		if method == "PUT" {
			path = "/api/v1/admin/delivery-zones"
		} else if method == "POST" {
			path += "/quote"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if role != "" {
			req.Header.Set("Authorization", "Bearer "+role)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d instead of %d: %s", method, w.Code, want, w.Body.String())
		}
		if expected != "" {
			var got, want any
			if json.Unmarshal(w.Body.Bytes(), &got) != nil || json.Unmarshal([]byte(expected), &want) != nil ||
				!reflect.DeepEqual(got, want) {
				t.Fatalf("%s: got %s, expected %s", method, w.Body.String(), expected)
			}
		}
		return w.Body.Bytes()
	}
	var initial domain.DeliveryZones
	if err := json.Unmarshal(call("GET", "", "", 200, ""), &initial); err != nil {
		t.Fatal(err)
	}
	checkInitialZones(t, initial)
	const first = `{"id":"00000000-0000-4000-8000-000000000001","name":"Север","price":0,"color":"#ABC123",
		"description":"в будни","boundary":[[60,30],[60,30.5],[60.5,30.5],[60.5,30]]}`
	const second = `{"id":"00000000-0000-4000-8000-000000000002","name":"Юг","price":12345,"color":"#abc123",
		"description":"","boundary":[[60,30],[60,31],[61,31],[61,30]]}`
	const custom = `{"zones":[` + first + "," + second + `]}`
	call("PUT", "", custom, 401, "")
	call("PUT", "customer", custom, 403, "")
	call("PUT", "admin", custom, 200, custom)
	call("GET", "", "", 200, custom)
	const north = `{"zone":{"id":"00000000-0000-4000-8000-000000000001","name":"Север",
		"price":0,"color":"#ABC123","description":"в будни"}}`
	const south = `{"zone":{"id":"00000000-0000-4000-8000-000000000002","name":"Юг",
		"price":12345,"color":"#abc123","description":""}}`
	call("POST", "", `{"point":[60.5,30.5]}`, 200, north)
	call("POST", "", `{"point":[60.7,30.5]}`, 200, south)
	call("POST", "", `{"point":[59.5,30.5]}`, 200, `{"zone":null}`)
	for _, invalid := range []string{
		`{}`, `{"point":null}`, `{"point":[60]}`, `{"point":[60,null]}`, `{"point":[60,30,1]}`,
		`{"point":[91,30]}`, `{"point":[60,-181]}`, `{"point":[60,30],"price":0}`,
	} {
		call("POST", "", invalid, 400, "")
	}
	const reordered = `{"zones":[` + second + "," + first + `]}`
	updated := strings.Replace(reordered, `"price":12345`, `"price":null`, 1)
	call("PUT", "admin", updated, 200, updated)
	call("POST", "", `{"point":[60.5,30.5]}`, 200, strings.Replace(south, "12345", "null", 1))
	for _, invalid := range []string{
		"{}", `{"zones":null}`, `{"boundaries":null,"notes":["","",""]}`, `{"zones":[` + first + "," + first + `]}`,
		strings.Replace(custom, `"price":0,`, "", 1),
		strings.Replace(custom, `"price":0`, `"price":1.5`, 1),
		strings.Replace(custom, `"description":"",`, "", 1),
		strings.Replace(custom, `"description":""`, `"description":null`, 1),
		strings.Replace(custom, `"price":0`, `"price":0,"other":true`, 1),
		strings.Replace(custom, "[60,30]", "[60,30,0]", 1),
		strings.Replace(custom, "[60,30.5],[60.5,30.5]", "[60.5,30.5],[60,30.5]", 1),
	} {
		call("PUT", "admin", invalid, 400, "")
	}
	call("GET", "", "", 200, updated)
	const empty = `{"zones":[]}`
	call("PUT", "admin", empty, 200, empty)
	call("GET", "", "", 200, empty)
	call("POST", "", `{"point":[60.5,30.5]}`, 200, `{"zone":null}`)
	var events int
	err := pool.QueryRow(t.Context(), "SELECT count(*) FROM outbox WHERE kind='catalog.changed'").Scan(&events)
	if err != nil || events != 3 {
		t.Fatalf("catalog events: %d, error: %v", events, err)
	}
}

func checkInitialZones(t *testing.T, initial domain.DeliveryZones) {
	t.Helper()
	if err := initial.Validate(); err != nil || len(initial.Zones) != 3 {
		t.Fatalf("invalid initial map: %d zones, error: %v", len(initial.Zones), err)
	}
	colors := []string{"#138258", "#c06b0a", "#3264bf"}
	const rad = math.Pi / 180
	const centerLat = 60.218955 * rad
	for i, zone := range initial.Zones {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		if zone.Name != fmt.Sprintf("Зона %d", i+1) || zone.ID != id || zone.Color != colors[i] ||
			zone.Price != nil || zone.Description != "" || len(zone.Boundary) != 64 {
			t.Fatalf("unexpected default zone %d: %+v", i, zone)
		}
		for _, point := range zone.Boundary {
			lat, deltaLng := point[0]*rad, (point[1]-30.283807)*rad
			cosine := math.Sin(centerLat)*math.Sin(lat) + math.Cos(centerLat)*math.Cos(lat)*math.Cos(deltaLng)
			if distance := math.Acos(cosine) * 6371.0088; math.Abs(distance-30*float64(i+1)) > 1e-6 {
				t.Fatalf("zone %d vertex %v is %.8f km from Agalatovo", i+1, point, distance)
			}
		}
	}
}
