package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	transport "github.com/Penlk/firewood/backend/internal/http/catalog"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	repo "github.com/Penlk/firewood/backend/internal/repository/catalog"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/testdb"
	service "github.com/Penlk/firewood/backend/internal/usecase/catalog"
)

type files struct{}

func (files) URL(id string) string                              { return "https://example.test/" + id }
func (files) Put(context.Context, string, string, []byte) error { return nil }
func (files) Delete(context.Context, string) error              { return nil }

func uploadPNG(t *testing.T, mux *http.ServeMux) domain.Image {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="photo.png"`},
		"Content-Type":        {"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/admin/images", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var img domain.Image
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &img) != nil || strings.Contains(w.Body.String(), "uploads/") {
		t.Fatalf("unexpected upload: %d %s", w.Code, w.Body.String())
	}
	return img
}

func TestCatalogPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	mux := http.NewServeMux()
	uc := service.New(repo.New(pool), postgres.NewManager(pool), files{}, outbox.New(pool))
	transport.New(uc).Register(mux)
	call := func(method, path, lang string, input any, status int, output any) {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "storage_key") {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if output != nil {
			if err := json.Unmarshal(w.Body.Bytes(), output); err != nil {
				t.Fatal(err)
			}
		}
	}

	var page domain.Page
	call("GET", "products?q=BIRCH&limit=1&offset=1", "en-US", nil, 200, &page)
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].Title != "Kiln-dried birch, 1 m³" {
		t.Fatalf("unexpected page: %+v", page)
	}
	call("GET", "products?q=БЕРЁЗ&offset=99", "ru", nil, 200, &page)
	if page.Total != 2 || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("unexpected empty page: %+v", page)
	}

	var category domain.Category
	call("POST", "admin/categories", "ru", nil, 400, nil)
	call("POST", "admin/categories", "ru", map[string]string{"title": "Опилки", "description": ""}, 201, &category)
	var pickup domain.Pickup
	call("POST", "admin/pickup-locations", "en", domain.PickupInput{Title: "Depot", Address: "Road"}, 201, &pickup)
	call("PUT", "admin/pickup-locations/"+pickup.ID, "ru", domain.PickupInput{Title: "Склад", Address: "Улица"}, 200, nil)
	var points []domain.Pickup
	call("GET", "pickup-locations", "en", nil, 200, &points)
	if !slices.Contains(points, pickup) {
		t.Fatalf("pickups: %+v", points)
	}

	photo := uploadPNG(t, mux).ID
	key, err := repo.New(pool).ImageKey(ctx, photo)
	if err != nil || key != "uploads/"+photo+".png" {
		t.Fatalf("image key: %s, error: %v", key, err)
	}
	birch := "00000000-0000-4000-8000-000000000100"
	desc := ""
	price := int64(0)
	in := domain.ProductInput{
		CategoryID: category.ID, Title: "Опилки", Description: &desc, Price: &price, ImageIDs: []string{photo, birch},
	}
	var product domain.Product
	call("POST", "admin/products", "ru", in, 201, &product)
	if len(product.Images) != 2 || product.Images[0].URL != (files{}).URL(photo) || product.Images[1].ID != birch {
		t.Fatalf("unexpected photos: %+v", product.Images)
	}
	call("DELETE", "admin/categories/"+category.ID, "ru", nil, 409, nil)
	call("DELETE", "admin/images/"+photo, "ru", nil, 409, nil)
	in.Title = "Sawdust"
	in.ImageIDs = []string{uuid.NewString()}
	call("PUT", "admin/products/"+product.ID, "en", in, 400, nil)
	call("GET", "products/"+product.ID, "en", nil, 200, &product)
	if product.Title != "Опилки" || len(product.Images) != 2 {
		t.Fatalf("failed update leaked: %+v", product)
	}
	in.ImageIDs = []string{}
	call("PUT", "admin/products/"+product.ID, "en", in, 200, &product)
	if product.Title != "Sawdust" || product.Images == nil || len(product.Images) != 0 {
		t.Fatalf("updated product: %+v", product)
	}
	call("GET", "products/"+product.ID, "ru", nil, 200, &product)
	if product.Title != "Опилки" {
		t.Fatal("lost original translation")
	}
	call("DELETE", "admin/images/"+photo, "ru", nil, 204, nil)
	call("DELETE", "admin/products/"+product.ID, "ru", nil, 204, nil)
	call("DELETE", "admin/categories/"+category.ID, "ru", nil, 204, nil)
	call("DELETE", "admin/pickup-locations/"+pickup.ID, "ru", nil, 204, nil)
	var changed, filesRemoved int
	err = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE kind='catalog.changed'),
        count(*) FILTER (WHERE kind='image.delete' AND payload->>'key'=$1) FROM outbox`, key).
		Scan(&changed, &filesRemoved)
	if err != nil || changed != 8 || filesRemoved != 1 {
		t.Fatalf("catalog events: %d, image events: %d, error: %v", changed, filesRemoved, err)
	}
}

type unavailableOutbox struct{}

func (unavailableOutbox) Enqueue(context.Context, string, any) error {
	return errors.New("outbox failure")
}

func TestRollbackWhenOutboxFails(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()
	catalog := repo.New(pool)
	uc := service.New(catalog, postgres.NewManager(pool), files{}, unavailableOutbox{})
	const id = "00000000-0000-4000-8000-000000000201"
	if err := uc.DeleteProduct(ctx, id); err == nil {
		t.Fatal("expected outbox failure")
	}
	product, err := uc.Product(ctx, id, "en")
	if err != nil || len(product.Images) != 1 {
		t.Fatalf("missing product or image after rollback: %+v %v", product, err)
	}
}
