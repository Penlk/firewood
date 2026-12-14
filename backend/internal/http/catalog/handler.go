package catalog

import (
	"context"
	"net/http"
	"strconv"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
	"github.com/Penlk/firewood/backend/internal/usecase/catalog"
)

type Handler struct {
	service *catalog.Usecase
}

func New(service *catalog.Usecase) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/categories", h.categories)
	mux.HandleFunc("GET /api/v1/categories/{id}", detail(h.service.Category))
	mux.HandleFunc("GET /api/v1/products", h.products)
	mux.HandleFunc("GET /api/v1/products/{id}", detail(h.service.Product))
	mux.HandleFunc("GET /api/v1/pickup-locations", h.pickups)
	mux.HandleFunc("GET /api/v1/delivery-zones", h.deliveryZones)
	mux.HandleFunc("POST /api/v1/delivery-zones/quote", h.deliveryQuote)

	mux.HandleFunc("POST /api/v1/admin/categories", save(h.service.SaveCategory))
	mux.HandleFunc("PUT /api/v1/admin/categories/{id}", save(h.service.SaveCategory))
	mux.HandleFunc("DELETE /api/v1/admin/categories/{id}", remove(h.service.DeleteCategory))
	mux.HandleFunc("POST /api/v1/admin/products", save(h.service.SaveProduct))
	mux.HandleFunc("PUT /api/v1/admin/products/{id}", save(h.service.SaveProduct))
	mux.HandleFunc("DELETE /api/v1/admin/products/{id}", remove(h.service.DeleteProduct))
	mux.HandleFunc("POST /api/v1/admin/pickup-locations", save(h.service.SavePickup))
	mux.HandleFunc("PUT /api/v1/admin/pickup-locations/{id}", save(h.service.SavePickup))
	mux.HandleFunc("DELETE /api/v1/admin/pickup-locations/{id}", remove(h.service.DeletePickup))
	mux.HandleFunc("PUT /api/v1/admin/delivery-zones", h.saveDeliveryZones)
	mux.HandleFunc("POST /api/v1/admin/images", h.upload)
	mux.HandleFunc("DELETE /api/v1/admin/images/{id}", remove(h.service.DeleteImage))
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		httpx.Error(w, err)
		return
	}
	httpx.JSON(w, status, value)
}

func (h *Handler) categories(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Categories(r.Context(), httpx.Language(r))
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) pickups(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Pickups(r.Context(), httpx.Language(r))
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) deliveryZones(w http.ResponseWriter, r *http.Request) {
	zones, err := h.service.DeliveryZones(r.Context())
	respond(w, http.StatusOK, zones, err)
}

func (h *Handler) deliveryQuote(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Point *domain.Point `json:"point"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		httpx.Error(w, err)
		return
	}
	if input.Point == nil || !input.Point.Valid() {
		httpx.Error(w, problem.Invalid("Укажите широту и долготу точки доставки."))
		return
	}
	zones, err := h.service.DeliveryZones(r.Context())
	respond(w, http.StatusOK, map[string]any{"zone": zones.TariffAt(*input.Point)}, err)
}

func (h *Handler) saveDeliveryZones(w http.ResponseWriter, r *http.Request) {
	var zones domain.DeliveryZones
	if err := httpx.Decode(r, &zones); err != nil {
		httpx.Error(w, err)
		return
	}
	respond(w, http.StatusOK, zones, h.service.SaveDeliveryZones(r.Context(), zones))
}

func (h *Handler) products(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Has("category_id") && !httpx.UUID(query.Get("category_id")) {
		httpx.Error(w, problem.Invalid("Некорректный UUID."))
		return
	}
	filter := domain.Filter{CategoryID: query.Get("category_id"), Search: query.Get("q"), Limit: 20}
	for key, dst := range map[string]*int{"limit": &filter.Limit, "offset": &filter.Offset} {
		if query.Has(key) {
			number, err := strconv.ParseUint(query.Get(key), 10, 63)
			if err != nil {
				httpx.Error(w, problem.Invalid("Неверные параметры страницы."))
				return
			}
			*dst = int(number)
		}
	}
	page, err := h.service.Products(r.Context(), httpx.Language(r), filter)
	respond(w, http.StatusOK, page, err)
}

func detail[T any](get func(context.Context, string, string) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !httpx.UUID(id) {
			httpx.Error(w, problem.Invalid("Некорректный UUID."))
			return
		}
		item, err := get(r.Context(), id, httpx.Language(r))
		respond(w, http.StatusOK, item, err)
	}
}

func save[In, Out any](put func(context.Context, string, string, In) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		status := http.StatusCreated
		if r.Method == http.MethodPut {
			if !httpx.UUID(id) {
				httpx.Error(w, problem.Invalid("Некорректный UUID."))
				return
			}
			status = http.StatusOK
		}
		var input In
		if err := httpx.Decode(r, &input); err != nil {
			httpx.Error(w, err)
			return
		}
		item, err := put(r.Context(), id, httpx.Language(r), input)
		respond(w, status, item, err)
	}
}

func remove(del func(context.Context, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !httpx.UUID(id) {
			httpx.Error(w, problem.Invalid("Некорректный UUID."))
			return
		}
		respond(w, http.StatusNoContent, nil, del(r.Context(), id))
	}
}
