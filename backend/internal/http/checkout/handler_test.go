package checkout

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOrderRequiresOneDeliveryModeAndExactFields(t *testing.T) {
	const customer = `{"customer":{"name":"Test","email":"a@example.com"},`
	const delivery = `"delivery":{"type":"delivery","address":"Street"}`
	for _, body := range []string{
		customer + delivery + "}",
		customer + delivery + `,"expected_total_price":null}`,
		customer + delivery + `,"expected_total_price":0,"price":0}`,
		customer + `"delivery":{"type":"pickup","address":"X","pickup_location_id":"00000000-0000-4000-8000-000000000301"},"expected_total_price":0}`,
		customer + `"delivery":{"type":"pickup","address":"X"},"expected_total_price":0}`,
		`{"customer":{"name":"Test","email":"a@example.com","telegram":null},` + delivery + `,"expected_total_price":0}`,
	} {
		req := httptest.NewRequest("POST", "/api/v1/receipts", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if order, err := decodeOrder(req); err == nil && order.Validate() == nil {
			t.Errorf("accepted invalid order: %s", body)
		}
	}
}

func TestDeliveryPointAndPrice(t *testing.T) {
	for _, tc := range []struct {
		delivery string
		valid    bool
	}{
		{`{"type":"delivery","address":"Street"}`, true},
		{`{"type":"delivery","address":"Street","point":[60,30]}`, true},
		{`{"type":"delivery","address":"Street","point":[60,30],"expected_price":null}`, true},
		{`{"type":"delivery","address":"Street","point":[60,30],"expected_price":0}`, true},
		{`{"type":"delivery","address":"Street","point":[60,30],"expected_price":125050}`, true},
		{`{"type":"delivery","address":"Street","point":null}`, false},
		{`{"type":"delivery","address":"Street","point":[null,30]}`, false},
		{`{"type":"delivery","address":"Street","point":[-91,30]}`, false},
		{`{"type":"delivery","address":"Street","expected_price":0}`, false},
		{`{"type":"delivery","address":"Street","point":[60,30],"price":0}`, false},
		{`{"type":"delivery","address":"Street","point":[60,30],"zone_id":"free"}`, false},
		{`{"type":"delivery","address":"Street","point":[60,30],"expected_price":-1}`, false},
		{`{"type":"delivery","address":"Street","point":[60,30],"expected_price":0.1}`, false},
		{`{"type":"pickup","pickup_location_id":"00000000-0000-4000-8000-000000000301","point":[60,30]}`, false},
	} {
		body := `{"customer":{"name":"Test","email":"a@example.com"},"expected_total_price":0,"delivery":` + tc.delivery + "}"
		req := httptest.NewRequest("POST", "/api/v1/receipts", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		order, err := decodeOrder(req)
		if (err == nil && order.Validate() == nil) != tc.valid {
			t.Errorf("delivery %s: order=%+v, error=%v", tc.delivery, order, err)
		}
	}
}
