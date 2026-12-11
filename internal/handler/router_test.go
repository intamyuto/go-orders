package handler

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

var testLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestMethodNotAllowed(t *testing.T) {
	router := NewRouter(nil, testLogger)
	for path, allow := range map[string]string{
		"/health":                  "GET",
		"/api/v1/orders":           "GET, POST",
		"/api/v1/orders/1":         "GET",
		"/api/v1/orders/1/status":  "PATCH",
		"/api/v1/orders/1/history": "GET",
	} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
			require.Equal(t, 405, w.Code)
			require.ElementsMatch(t, strings.Split(allow, ", "), w.Header().Values("Allow"))
		})
	}
}

func TestRecoveryReturnsSafeError(t *testing.T) {
	handler := recoveryMiddleware(testLogger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("private details")
	}))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	require.Equal(t, 500, w.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, w.Body.String())
}

func TestOrderAPI(t *testing.T) {
	router := NewRouter(service.NewOrderService(memory.NewOrderRepository()), testLogger)
	const base = "/api/v1/orders"
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/health", "", 200, `"ok"`},
		{"POST", base, `{"items":[]}`, 400, "INVALID_ORDER"},
		{"POST", base, `{}{}`, 400, "INVALID_JSON"},
		{"GET", base + "/1", "", 404, "ORDER_NOT_FOUND"},
		{"POST", base, `{"items":[{"name":"Book","quantity":2,"price":50}]}`, 201, `"total_price":100`},
		{"GET", base, "", 200, `"id":1`},
		{"GET", base + "/1", "", 200, `"status":"new"`},
		{"PATCH", base + "/1/status", `{"status":"completed"}`, 409, "INVALID_STATUS_TRANSITION"},
		{"PATCH", base + "/1/status", `{"status":"processing"}`, 200, `"status":"processing"`},
		{"GET", base + "/1/history", "", 200, `"status":"processing"`},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		require.Equal(t, tc.status, w.Code, tc.path)
		require.Contains(t, w.Body.String(), tc.want)
		require.NotEmpty(t, w.Header().Get("X-Request-ID"))
	}
}
