package routes_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/wire"
)

func TestPersianAPIResponses(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{
		PasswordResetController: shared.NewPasswordResetController(&resetAPI{}),
	}, nil)

	for _, test := range []struct {
		name, method, path, input, want string
		status                          int
	}{
		{"invalid province", http.MethodGet, "/v1/cities?province=invalid", "", "استان انتخاب‌شده معتبر نیست.", http.StatusBadRequest},
		{"unknown route", http.MethodGet, "/v1/unknown-route", "", "مسیر درخواستی پیدا نشد.", http.StatusNotFound},
		{"successful reset", http.MethodPost, "/v1/job-seekers/reset-password", `{"reset_token":"token","new_password":"password"}`, "رمز عبور با موفقیت تغییر کرد. با رمز جدید وارد شوید.", http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.input))
			request.Header.Set("Accept-Language", "en-US, fa;q=0.2")
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			var body controllers.ErrorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || body.Message != test.want || body.Messages != nil {
				t.Fatalf("unexpected response %d: %s", response.Code, response.Body)
			}
			if test.status >= http.StatusBadRequest && body.StatusCode != test.status {
				t.Fatalf("unexpected statusCode: %d", body.StatusCode)
			}
			if response.Header().Get("Content-Language") != "fa" {
				t.Fatalf("unexpected Content-Language: %q", response.Header().Get("Content-Language"))
			}
		})
	}
}

func TestDefaultRouteLanguage(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)

	for _, test := range []struct {
		name   string
		accept string
	}{
		{"default", ""},
		{"unknown language", "de"},
		{"Persian region", "fa-IR"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/cities?province=invalid", nil)
			request.Header.Set("Accept-Language", test.accept)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			var body controllers.ErrorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || body.StatusCode != response.Code || body.Message != "استان انتخاب‌شده معتبر نیست." || body.Messages != nil {
				t.Fatalf("unexpected response %d: %s", response.Code, response.Body)
			}
			if response.Header().Get("Content-Language") != "fa" {
				t.Fatalf("unexpected localization headers: %v", response.Header())
			}
		})
	}
}

func TestRecoveryRespondsInPersian(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)
	invalid := exceptions.NewValidationErrors()
	invalid.AddError("phone", "required")

	for _, test := range []struct {
		name        string
		value       any
		status      int
		message     string
		field       string
		header      string
		valueHeader string
	}{
		{name: "binding", value: exceptions.NewBindingError(errors.New("private details")), status: 400, message: "فرمت ورودی نادرست است."},
		{name: "wrapped_validation", value: fmt.Errorf("private details: %w", invalid), status: 422, field: "بخش شماره تماس باید کامل شود."},
		{name: "wrapped_domain_error", value: fmt.Errorf("private details: %w", domainerrors.ErrOTPTooSoon), status: 429, message: "برای درخواست رمز یک‌بارمصرف جدید کمی صبر کنید.", header: "Retry-After", valueHeader: "60"},
		{name: "auth", value: exceptions.NewInvalidTokenError(), status: 401, message: "توکن ورود معتبر نیست.", header: "WWW-Authenticate", valueHeader: "Bearer"},
		{name: "internal_error", value: errors.New("private details"), status: 500, message: "خطایی رخ داده است، لطفاً دوباره تلاش کنید."},
		{name: "non_error_panic", value: "private details", status: 500, message: "خطایی رخ داده است، لطفاً دوباره تلاش کنید."},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := "/recovery/" + test.name
			router.GET(path, func(*gin.Context) { panic(test.value) })
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("Accept-Language", "en")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			var body controllers.ErrorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || body.StatusCode != test.status || body.Message != test.message ||
				response.Header().Get("Content-Language") != "fa" || strings.Contains(response.Body.String(), "private details") {
				t.Fatalf("unexpected response %d: %s", response.Code, response.Body)
			}
			if test.field != "" && (body.Messages == nil || (*body.Messages)["phone"] != test.field) {
				t.Fatalf("unexpected validation messages: %s", response.Body)
			}
			if test.header != "" && response.Header().Get(test.header) != test.valueHeader {
				t.Fatalf("unexpected %s header: %v", test.header, response.Header())
			}
		})
	}
}
