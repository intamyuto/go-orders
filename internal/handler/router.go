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
	"github.com/go-chi/chi/v5/middleware"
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
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 404, errorResponse{"route not found", "NOT_FOUND"})
	})
	swagger := http.StripPrefix("/swagger", http.FileServer(http.Dir("docs")))
	router.Get("/swagger/", swagger.ServeHTTP)
	router.Get("/swagger/index.html", swagger.ServeHTTP)
	router.Get("/swagger/swagger.json", swagger.ServeHTTP)
	router.Get("/health", h.health)
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.get)
		r.Patch("/{id}/status", h.update)
		r.Get("/{id}/history", h.history)
	})

	return router
}

type errorResponse struct {
	Error string `json:"error" validate:"required"`
	Code  string `json:"code" validate:"required"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type Health struct {
	Status string `json:"status" validate:"required"`
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		writeJSON(w, 400, errorResponse{"invalid JSON body", "INVALID_JSON"})
		return false
	}
	return true
}

var internalError = errorResponse{"internal server error", "INTERNAL_ERROR"}

func (h *Handler) respond(w http.ResponseWriter, status int, value any, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, value)
	case errors.Is(err, order.ErrInvalidOrder):
		writeJSON(w, 400, errorResponse{"invalid order", "INVALID_ORDER"})
	case errors.Is(err, order.ErrInvalidStatus):
		writeJSON(w, 400, errorResponse{"invalid status", "INVALID_STATUS"})
	case errors.Is(err, order.ErrOrderNotFound):
		writeJSON(w, 404, errorResponse{"order not found", "ORDER_NOT_FOUND"})
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeJSON(w, 409, errorResponse{"status transition is not allowed", "INVALID_STATUS_TRANSITION"})
	default:
		h.logger.Error("order service failed", "error", err)
		writeJSON(w, 500, internalError)
	}
}

// @Summary Health
// @Produce json
// @Success 200 {object} Health
// @Failure 500 {object} errorResponse
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, Health{Status: "ok"})
}

// @Summary Create order
// @Produce json
// @Accept json
// @Param input body order.CreateOrderInput true "Request body"
// @Success 201 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if !decode(w, r, &input) {
		return
	}
	result, err := h.service.Create(r.Context(), input)
	h.respond(w, 201, result, err)
}

// @Summary List orders
// @Produce json
// @Success 200 {array} order.Order
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.List(r.Context())
	h.respond(w, 200, result, err)
}

// @Summary Get order
// @Produce json
// @Param id path int64 true "Order ID" minimum(1)
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errorResponse{"invalid order ID", "INVALID_ID"})
		return
	}

	result, err := h.service.GetByID(r.Context(), id)
	h.respond(w, 200, result, err)
}

// @Summary Change status
// @Produce json
// @Param id path int64 true "Order ID" minimum(1)
// @Accept json
// @Param input body order.UpdateStatusInput true "Request body"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 409 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errorResponse{"invalid order ID", "INVALID_ID"})
		return
	}
	var input order.UpdateStatusInput
	if !decode(w, r, &input) {
		return
	}
	result, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	h.respond(w, 200, result, err)
}

// @Summary Status history
// @Produce json
// @Param id path int64 true "Order ID" minimum(1)
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errorResponse{"invalid order ID", "INVALID_ID"})
		return
	}

	result, err := h.service.History(r.Context(), id)
	h.respond(w, 200, result, err)
}
