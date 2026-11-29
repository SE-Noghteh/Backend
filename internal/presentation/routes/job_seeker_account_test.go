package routes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers/v1/job_seeker"
	"zedlancer/backend/wire"
)

type accountAPI struct {
	usecase.JobSeekerService
	jobSeekerAuthStub
	id                    uint64
	phone, code, password string
	calls                 int
	err                   error
}

func (s *accountAPI) RequestPhoneChange(_ context.Context, id uint64, phone string) error {
	s.calls++
	s.id, s.phone = id, phone
	return s.err
}
func (s *accountAPI) VerifyPhoneChange(_ context.Context, id uint64, in usecase.VerifySignupOTP) (*entities.JobSeeker, error) {
	s.calls++
	s.id, s.phone, s.code = id, in.Phone, in.OTP
	return &entities.JobSeeker{ID: id, Phone: in.Phone}, s.err
}
func (s *accountAPI) DeleteAccount(_ context.Context, id uint64, password string) error {
	s.calls++
	s.id, s.password = id, password
	return s.err
}

func TestJobSeekerAccountRoutes(t *testing.T) {
	for _, endpoint := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/v1/job-seekers/phone-change", `{"new_phone":"09129876543"}`, 202},
		{http.MethodPost, "/v1/job-seekers/phone-change/verify", `{"new_phone":"09129876543","otp":"123456"}`, 200},
		{http.MethodDelete, "/v1/job-seekers/me", `{"password":"current-password"}`, 200},
	} {
		for _, scenario := range []string{"success", "anonymous", "invalid token", "missing field", "invalid JSON", "oversized", "service error"} {
			t.Run(endpoint.method+endpoint.path+scenario, func(t *testing.T) {
				s := &accountAPI{}
				router := newTestRouter(wire.GeneralControllers{
					JobSeekerController:     jobseeker.NewJobSeekerController(s),
					JobSeekerAuthController: jobseeker.NewJobSeekerAuthController(s),
				}, s)
				body, token, want := endpoint.body, "Bearer test-token", endpoint.status
				switch scenario {
				case "anonymous":
					token, want = "", 401
				case "invalid token":
					token, want = "Bearer invalid", 401
				case "missing field":
					body, want = `{}`, 400
				case "invalid JSON":
					body, want = `{`, 400
				case "oversized":
					body, want = `{"password":"`+strings.Repeat("x", 17*1024)+`"}`, 400
				case "service error":
					s.err, want = domainerrors.ErrInvalidCredentials, 401
				}
				req := httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", token)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				if response.Code != want {
					t.Fatalf("got %d, want %d: %s", response.Code, want, response.Body.String())
				}
				if scenario == "success" || scenario == "service error" {
					if scenario == "success" && endpoint.method == http.MethodDelete {
						var result jobseeker.DeleteJobSeekerResponse
						if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Message != "حساب با موفقیت حذف شد." {
							t.Fatalf("missing deletion success message: %s", response.Body.String())
						}
					}
					if s.calls != 1 || s.id != 7 {
						t.Fatal("request did not use authenticated account")
					}
					if endpoint.method == http.MethodDelete && s.password != "current-password" {
						t.Fatal("password missing")
					}
					if endpoint.method == http.MethodPost && s.phone != "09129876543" {
						t.Fatal("new phone missing")
					}
					if strings.HasSuffix(endpoint.path, "/verify") && s.code != "123456" {
						t.Fatal("OTP missing")
					}
				} else if s.calls != 0 {
					t.Fatal("invalid/unauthenticated request reached service")
				}
			})
		}
	}
}
