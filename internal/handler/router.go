package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

func NewRouter(service OrderService, logger *slog.Logger) http.Handler {
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.Handler())
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.getByID)
		r.Patch("/{id}/status", h.updateStatus)
		r.Get("/{id}/history", h.history)
	})

	return router
}

// health godoc
// @Summary Проверка доступности сервиса
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// create godoc
// @Summary Создать заказ
// @Tags orders
// @Accept json
// @Produce json
// @Param input body order.CreateOrderInput true "Позиции заказа"
// @Success 201 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput

	if !decodeJSON(r.Body, &input) {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid JSON",
			Code:  "INVALID_JSON",
		})
		return
	}

	created, err := h.service.Create(r.Context(), input)

	if err != nil {
		h.writeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// list godoc
// @Summary Получить список заказов
// @Tags orders
// @Produce json
// @Success 200 {array} order.Order
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orders, err := h.service.List(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, orders)
}

// getByID godoc
// @Summary Получить заказ по ID
// @Tags orders
// @Produce json
// @Param id path int true "ID заказа"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id} [get]
func (h *Handler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid order id",
			Code:  "INVALID_ID",
		})
		return
	}

	foundOrder, err := h.service.GetByID(r.Context(), id)

	if err != nil {
		h.writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, foundOrder)
}

// updateStatus godoc
// @Summary Изменить статус заказа
// @Tags orders
// @Accept json
// @Produce json
// @Param id path int true "ID заказа"
// @Param input body order.UpdateStatusInput true "Новый статус"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 409 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid order ID",
			Code:  "INVALID_ID",
		})
		return
	}

	var input order.UpdateStatusInput

	if !decodeJSON(r.Body, &input) {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid JSON",
			Code:  "INVALID_JSON",
		})
		return
	}

	updated, err := h.service.UpdateStatus(r.Context(), id, input.Status)

	if err != nil {
		h.writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// history godoc
// @Summary Получить историю статусов заказа
// @Tags orders
// @Produce json
// @Param id path int true "ID заказа"
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid order id",
			Code:  "INVALID_ID",
		})
		return
	}

	foundHistory, err := h.service.History(r.Context(), id)

	if err != nil {
		h.writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, foundHistory)
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func decodeJSON(body io.Reader, target any) bool {
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(target); err != nil {
		return false
	}
	var extra any
	return decoder.Decode(&extra) == io.EOF
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, order.ErrInvalidOrder):
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid order",
			Code:  "INVALID_ORDER",
		})
	case errors.Is(err, order.ErrInvalidStatus):
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid status",
			Code:  "INVALID_STATUS",
		})
	case errors.Is(err, order.ErrOrderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{
			Error: "order not found",
			Code:  "ORDER_NOT_FOUND",
		})
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeJSON(w, http.StatusConflict, errorResponse{
			Error: "status transition is not allowed",
			Code:  "INVALID_STATUS_TRANSITION",
		})
	default:
		h.logger.Error("request failed", slog.Any("error", err))
		writeJSON(w, http.StatusInternalServerError, errorResponse{
			Error: "internal server error",
			Code:  "INTERNAL_ERROR",
		})
	}
}
