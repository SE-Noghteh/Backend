package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"zedlancer/backend/internal/presentation/middleware"
)

func TestCORSHTTPHandler(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	handler := middleware.NewCORSMiddleware().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			t.Error("preflight reached downstream handler")
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	for _, tt := range []struct {
		method string
		status int
	}{
		{http.MethodOptions, http.StatusNoContent},
		{http.MethodGet, http.StatusNotFound},
	} {
		request := httptest.NewRequest(tt.method, "/missing", nil)
		request.Header.Set("Origin", "https://app.example.com")
		if tt.method == http.MethodOptions {
			request.Header.Set("Access-Control-Request-Method", http.MethodGet)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tt.status || response.Body.Len() != 0 {
			t.Errorf("%s returned status %d and body %q", tt.method, response.Code, response.Body)
		}
		if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
			t.Errorf("%s allowed origin = %q", tt.method, got)
		}
	}
}
