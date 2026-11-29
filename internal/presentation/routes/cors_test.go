package routes_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zedlancer/backend/wire"
)

func TestCORSPreflight(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	router := newTestRouter(wire.GeneralControllers{}, &jobSeekerAuthStub{})
	request := httptest.NewRequest(http.MethodOptions, "/v1/job-seekers/me", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	request.Header.Set("Access-Control-Request-Headers", "authorization, content-type, idempotency-key, x-signup-tracking-code")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("allowed origin = %q, want *", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("unexpected credentials header %q", got)
	}
	if got := strings.ToLower(response.Header().Get("Access-Control-Allow-Headers")); got != "authorization,content-type,idempotency-key,x-signup-tracking-code" {
		t.Fatalf("unexpected allowed headers %q", got)
	}
	if got := response.Header().Get("Access-Control-Max-Age"); got != "43200" {
		t.Fatalf("max age = %q, want 43200", got)
	}
}

func TestCORSAllowedOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:3000, https://app.example.com ")
	router := newTestRouter(wire.GeneralControllers{}, nil)
	for _, tt := range []struct {
		origin      string
		status      int
		allowOrigin string
		credentials string
	}{
		{"http://localhost:3000", http.StatusOK, "http://localhost:3000", "true"},
		{"https://app.example.com", http.StatusOK, "https://app.example.com", "true"},
		{"https://other.example.com", http.StatusForbidden, "", ""},
		{"", http.StatusOK, "", ""},
	} {
		request := httptest.NewRequest(http.MethodGet, "/v1/provinces", nil)
		if tt.origin != "" {
			request.Header.Set("Origin", tt.origin)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != tt.status || response.Header().Get("Access-Control-Allow-Origin") != tt.allowOrigin || response.Header().Get("Access-Control-Allow-Credentials") != tt.credentials {
			t.Errorf("origin %q returned status %d and headers %v", tt.origin, response.Code, response.Header())
		}
	}
}
