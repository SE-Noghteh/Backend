package routes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/valueobjects"
	adminapi "zedlancer/backend/internal/presentation/controllers/v1/admin"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

type correctionFieldsAdminAuth struct {
	usecase.AdminService
}

func (correctionFieldsAdminAuth) Authenticate(_ context.Context, token string) (string, error) {
	if token != "test-admin" {
		return "", domainerrors.ErrUnauthenticated
	}
	return "admin", nil
}

func TestAdminSignupCorrectionFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := correctionFieldsAdminAuth{}
	routes.SetUpRoutes(router, &wire.Application{
		AdminService: auth,
		Controllers: &wire.Controllers{GeneralControllers: &wire.GeneralControllers{
			AdminController: adminapi.NewAdminController(auth),
		}},
	})

	const path = "/v1/admin/signup-correction-fields"
	request := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	if resp := request(""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous request got %d", resp.Code)
	}
	if resp := request("test-job-seeker"); resp.Code != http.StatusUnauthorized {
		t.Fatalf("job seeker request got %d", resp.Code)
	}
	resp := request("test-admin")
	var catalog map[enums.AccountRole][]adminapi.SignupCorrectionField
	if err := json.Unmarshal(resp.Body.Bytes(), &catalog); err != nil || resp.Code != http.StatusOK || len(catalog) != 4 {
		t.Fatalf("unexpected catalog response: %d %s (%v)", resp.Code, resp.Body, err)
	}

	for _, role := range []enums.AccountRole{enums.RoleJobSeeker, enums.RoleParent, enums.RoleIndividualEmployer, enums.RoleLegalEmployer} {
		fields, documents := valueobjects.SignupFields(role)
		want := append(slices.Clone(fields), documents...)
		want = append(want, "password")
		var actual []string
		for _, field := range catalog[role] {
			actual = append(actual, field.Field)
			if field.LabelEN == "" || field.LabelFA == "" || field.IsFile != slices.Contains(documents, field.Field) ||
				field.Reviewable != (field.Field != "password") {
				t.Fatalf("invalid %s field metadata: %+v", role, field)
			}
			if field.Field == "birth_date" && !slices.Equal(field.MultipartFields, []string{"birth_year", "birth_month", "birth_day"}) {
				t.Fatalf("invalid date fields: %+v", field.MultipartFields)
			}
		}
		if !slices.Equal(actual, want) {
			t.Fatalf("%s fields = %v, want %v", role, actual, want)
		}
	}
}
