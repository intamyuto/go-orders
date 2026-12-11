package orders_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/order-service/internal/handler"
	"github.com/stretchr/testify/require"
)

// Run from the project root, just like make run.
func TestSwagger(t *testing.T) {
	router := handler.NewRouter(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for path, want := range map[string]string{
		"/swagger/":             "SwaggerUIBundle",
		"/swagger/swagger.json": "/api/v1/orders",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, w.Code, path)
		require.Contains(t, w.Body.String(), want)
	}
}
