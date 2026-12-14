package checkout

import (
	"encoding/json"
	"net/http"
	"strings"

	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
	"github.com/Penlk/firewood/backend/internal/usecase/checkout"
)

const cookieName = "firewood_cart"

type Handler struct {
	service *checkout.Usecase
	secure  bool
}

func New(service *checkout.Usecase, secureCookies bool) *Handler {
	return &Handler{service: service, secure: secureCookies}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cart", h.cart)
	mux.HandleFunc("PUT /api/v1/cart/items/{product_id}", h.item)
	mux.HandleFunc("DELETE /api/v1/cart/items/{product_id}", h.item)
	mux.HandleFunc("POST /api/v1/receipts", h.create)
	mux.HandleFunc("GET /api/v1/receipts/{receipt_id}", h.receipt)
}

func owner(r *http.Request) domain.Owner {
	result := domain.Owner{UserID: httpx.UserID(r)}
	if c, err := r.Cookie(cookieName); err == nil {
		result.GuestToken = c.Value
	}
	return result
}

func (h *Handler) cart(w http.ResponseWriter, r *http.Request) {
	cart, token, err := h.service.Cart(r.Context(), owner(r), httpx.Language(r))
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if token != "" {
		http.SetCookie(w, &http.Cookie{
			Name: cookieName, Value: token, Path: "/api/v1", HttpOnly: true, Secure: h.secure,
			SameSite: http.SameSiteLaxMode, MaxAge: int(checkout.GuestLifetime.Seconds()),
		})
	}
	httpx.JSON(w, http.StatusOK, cart)
}

func (h *Handler) item(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("product_id")
	if !httpx.UUID(productID) {
		httpx.Error(w, problem.Invalid("Некорректный UUID."))
		return
	}
	var cart domain.Cart
	var err error
	if r.Method == http.MethodPut {
		var input struct {
			Quantity int64 `json:"quantity"`
		}
		if err := httpx.Decode(r, &input); err != nil {
			httpx.Error(w, err)
			return
		}
		cart, err = h.service.Put(r.Context(), owner(r), productID, input.Quantity, httpx.Language(r))
	} else {
		cart, err = h.service.Remove(r.Context(), owner(r), productID, httpx.Language(r))
	}
	if err != nil {
		httpx.Error(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, cart)
}

func decodeOrder(r *http.Request) (domain.Order, error) {
	var input struct {
		Customer      map[string]string          `json:"customer"`
		Delivery      map[string]json.RawMessage `json:"delivery"`
		ExpectedTotal *int64                     `json:"expected_total_price"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return domain.Order{}, err
	}
	customer := input.Customer
	telegram, present := customer["telegram"]
	if input.ExpectedTotal == nil || (!present && len(customer) != 2) ||
		(present && (len(customer) != 3 || strings.TrimSpace(telegram) == "")) {
		return domain.Order{}, problem.Invalid("Укажите имя, корректную почту и стоимость товаров.")
	}
	order := domain.Order{
		Customer:      domain.Contact{Name: customer["name"], Email: customer["email"], Telegram: telegram},
		ExpectedTotal: *input.ExpectedTotal,
	}
	if err := decodeDelivery(input.Delivery, &order); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

func decodeDelivery(fields map[string]json.RawMessage, order *domain.Order) error {
	invalid := problem.Invalid("Проверьте способ получения и адрес.")
	if json.Unmarshal(fields["type"], &order.DeliveryType) != nil {
		return invalid
	}
	if order.DeliveryType == "pickup" {
		if len(fields) != 2 || json.Unmarshal(fields["pickup_location_id"], &order.PickupID) != nil {
			return invalid
		}
		return nil
	}
	if order.DeliveryType != "delivery" || json.Unmarshal(fields["address"], &order.Address) != nil {
		return invalid
	}
	if len(fields) == 2 {
		return nil
	}
	if json.Unmarshal(fields["point"], &order.Point) != nil || order.Point == nil {
		return problem.Invalid("Проверьте координаты доставки.")
	}
	if len(fields) == 3 {
		return nil
	}
	if len(fields) != 4 || json.Unmarshal(fields["expected_price"], &order.ExpectedDeliveryPrice) != nil {
		return problem.Invalid("Проверьте ожидаемую стоимость доставки.")
	}
	return nil
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if !httpx.UUID(key) || len(r.Header.Values("Idempotency-Key")) != 1 {
		httpx.Error(w, problem.Invalid("Укажите UUID в ключе оформления."))
		return
	}
	order, err := decodeOrder(r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	receipt, err := h.service.Create(r.Context(), owner(r), order, key, httpx.Language(r))
	if err != nil {
		httpx.Error(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, receipt)
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("receipt_id")
	if !httpx.UUID(id) {
		httpx.Error(w, problem.Invalid("Некорректный UUID."))
		return
	}
	receipt, err := h.service.Receipt(r.Context(), owner(r), id, httpx.Language(r))
	if err != nil {
		httpx.Error(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, receipt)
}
