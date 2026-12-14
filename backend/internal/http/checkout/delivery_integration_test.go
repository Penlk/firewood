package checkout_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	transport "github.com/Penlk/firewood/backend/internal/http/checkout"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	zonesrepo "github.com/Penlk/firewood/backend/internal/repository/catalog"
	repo "github.com/Penlk/firewood/backend/internal/repository/checkout"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/testdb"
	"github.com/Penlk/firewood/backend/internal/usecase/checkout"
)

func TestReceiptUsesCurrentDeliveryTariff(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	zones := zonesrepo.New(pool)
	data, err := zones.DeliveryZones(ctx)
	if err != nil {
		t.Fatal(err)
	}
	price := int64(125050)
	data.Zones[0].Name = "Посёлок"
	data.Zones[0].Description = "По субботам"
	data.Zones[0].Price = &price
	if err := zones.SaveDeliveryZones(ctx, data); err != nil {
		t.Fatal(err)
	}

	svc := checkout.New(repo.New(pool), postgres.NewManager(pool), outbox.New(pool))
	mux := http.NewServeMux()
	transport.New(svc, false).Register(mux)
	_, token, err := svc.Cart(ctx, domain.Owner{}, "ru")
	if err != nil {
		t.Fatal(err)
	}
	guest := domain.Owner{GuestToken: token}
	if _, err := svc.Put(ctx, guest, "00000000-0000-4000-8000-000000000201", 1, "ru"); err != nil {
		t.Fatal(err)
	}
	key := uuid.NewString()
	create := func(body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/receipts", strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "firewood_cart", Value: token})
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("got %d, want %d: %s", w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const body = `{"customer":{"name":"Test","email":"a@example.com"},"expected_total_price":420000,
		"delivery":{"type":"delivery","address":"Street","point":[60.22,30.28],"expected_price":125050}}`
	for _, stale := range []string{"0", "125051", "null"} {
		result := create(strings.Replace(body, "125050", stale, 1), 409)
		if !strings.Contains(string(result), "delivery_price_changed") {
			t.Fatalf("wrong conflict: %s", result)
		}
	}
	var receipt domain.Receipt
	if err := json.Unmarshal(create(body, 201), &receipt); err != nil {
		t.Fatal(err)
	}
	check := func(r domain.Receipt) {
		t.Helper()
		d := r.Delivery
		if r.ID == "" || r.ID != receipt.ID || r.TotalPrice != 420000 ||
			r.TotalWithDelivery == nil || *r.TotalWithDelivery != 545050 ||
			d.Zone == nil || d.Zone.ID != data.Zones[0].ID || d.Zone.Price == nil || *d.Zone.Price != price ||
			d.Zone.Name != "Посёлок" || d.Zone.Description != "По субботам" ||
			d.Point == nil || *d.Point != (catalog.Point{60.22, 30.28}) {
			t.Fatalf("bad receipt: %+v, zone=%+v", r, d.Zone)
		}
	}
	check(receipt)
	if err := zones.SaveDeliveryZones(ctx, catalog.DeliveryZones{Zones: []catalog.DeliveryZone{}}); err != nil {
		t.Fatal(err)
	}
	var retry, event domain.Receipt
	if err := json.Unmarshal(create(body, 201), &retry); err != nil {
		t.Fatal(err)
	}
	check(retry)
	saved, err := svc.Receipt(ctx, guest, receipt.ID, "en")
	if err != nil {
		t.Fatal(err)
	}
	check(saved)
	create(strings.Replace(body, "60.22", "60.23", 1), 409)
	const query = "SELECT payload FROM outbox WHERE kind='receipt.created'"
	if err := pool.QueryRow(ctx, query).Scan(&event); err != nil {
		t.Fatal(err)
	}
	check(event)
}
