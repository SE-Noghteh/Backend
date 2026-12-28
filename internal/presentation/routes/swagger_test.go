package routes_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/presentation/controllers/v1/job_seeker"
	"zedlancer/backend/wire"
)

func TestSwaggerServesUIAndSignupEndpoints(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{
		JobSeekerController:     jobseeker.NewJobSeekerController(nil),
		JobSeekerAuthController: jobseeker.NewJobSeekerAuthController(nil),
	}, nil)
	for _, path := range []string{"/swagger/index.html", "/swagger/swagger-initializer.js", "/swagger/swagger-ui-bundle.js", "/swagger/swagger-ui.css", "/swagger/doc.json", "/v1/job-seekers/signup-options", "/v1/legal-employers/signup-options"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, response.Code)
		}
		if path == "/swagger/swagger-initializer.js" && !strings.Contains(response.Body.String(), "/swagger/doc.json") {
			t.Fatal("Swagger UI must load the local specification")
		}
	}
}

func TestSwaggerV1Contract(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET /swagger/doc.json returned %d", response.Code)
	}
	var spec struct {
		BasePath    string                                `json:"basePath"`
		Host        string                                `json:"host"`
		Paths       map[string]map[string]json.RawMessage `json:"paths"`
		Definitions map[string]struct {
			Enum     []string `json:"enum"`
			Required []string `json:"required"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	if spec.BasePath != "/v1" || spec.Host != "" {
		t.Fatal("Swagger must use /v1 on the current host and port")
	}

	t.Run("public password reset", func(t *testing.T) {
		groups := []string{"job-seekers", "parents", "individual-employers", "legal-employers"}
		var resetPaths []string
		for _, group := range groups {
			for _, step := range []string{"forgot-password", "verify-reset-otp", "reset-password"} {
				resetPaths = append(resetPaths, "/"+group+"/"+step)
			}
		}
		for _, path := range resetPaths {
			var operation struct {
				Security []json.RawMessage `json:"security"`
			}
			if err := json.Unmarshal(spec.Paths[path]["post"], &operation); err != nil {
				t.Fatalf("missing password reset endpoint %s: %v", path, err)
			}
			if len(operation.Security) != 0 {
				t.Fatal("password reset endpoint must be public", path)
			}
		}
	})

	t.Run("finance routes", func(t *testing.T) {
		for _, path := range []string{
			"/employer/wallet/top-up", "/employer/work-collaborations/{id}/wallet/top-up",
		} {
			if _, found := spec.Paths[path]; found {
				t.Fatalf("legacy top-up route is still documented: %s", path)
			}
		}
		for _, path := range []string{
			"/employer/finance/summary", "/job-seekers/finance/summary", "/employer/finance/top-ups",
			"/job-seekers/finance/withdrawals", "/admin/finance/ledger",
		} {
			if len(spec.Paths[path]) == 0 {
				t.Fatalf("missing finance route: %s", path)
			}
		}
	})

	t.Run("operation tags", func(t *testing.T) {
		for path, methods := range spec.Paths {
			var expected string
			switch {
			case path == "/tickets", strings.HasPrefix(path, "/tickets/"), path == "/admin/tickets", strings.HasPrefix(path, "/admin/tickets/"):
				expected = "Ticket"
			case strings.HasSuffix(path, "/forgot-password"), strings.HasSuffix(path, "/verify-reset-otp"), strings.HasSuffix(path, "/reset-password"):
				expected = "Password reset"
			case path == "/contracts/{id}", path == "/employer/contracts", path == "/job-seekers/contracts":
				expected = "Internship agreements"
			case strings.HasPrefix(path, "/employer/applications"):
				expected = "Job applications"
			case strings.HasPrefix(path, "/employer/work-collaborations"):
				expected = "Employer work collaborations"
			case strings.HasPrefix(path, "/job-seekers/work-collaborations"):
				expected = "Job seeker work collaborations"
			case strings.HasPrefix(path, "/admin/work-collaborations"):
				expected = "Admin work collaborations"
			case strings.HasPrefix(path, "/employer/work-agreements"):
				expected = "Employer work agreements"
			case strings.HasPrefix(path, "/job-seekers/work-agreements"):
				expected = "Job seeker work agreements"
			case strings.HasPrefix(path, "/parents/work-agreements"):
				expected = "Parent work agreements"
			case strings.HasPrefix(path, "/admin/work-agreements"):
				expected = "Admin work agreements"
			case strings.HasPrefix(path, "/employer/finance/"):
				expected = "Employer finance"
			case strings.HasPrefix(path, "/job-seekers/finance/"):
				expected = "Job seeker finance"
			case strings.HasPrefix(path, "/admin/finance/"):
				expected = "Admin finance"
			case strings.HasPrefix(path, "/admin/"):
				expected = "Admin"
			case strings.HasPrefix(path, "/job-seekers/internships") && strings.Contains(path, "/learning"):
				expected = "Internship learning"
			case path == "/job-seekers/internships":
				expected = "Internship courses"
			case strings.HasPrefix(path, "/job-seekers/"):
				expected = "Job seekers"
			case strings.HasPrefix(path, "/parents/"):
				expected = "Parents"
			case strings.HasPrefix(path, "/individual-employers/"):
				expected = "Individual employers"
			case strings.HasPrefix(path, "/legal-employers/"):
				expected = "Legal employers"
			default:
				continue
			}
			for method, raw := range methods {
				expectedTag := expected
				switch path {
				case "/job-seekers/contracts/{id}/cancellation":
					expectedTag = "Internship funding"
				case "/job-seekers/contracts/{id}/deliveries":
					expectedTag = "Internship execution"
				case "/admin/contracts/{id}/settlement":
					expectedTag = "Internship completion"
				default:
					if !strings.Contains(path, "/finance/") && (strings.Contains(path, "/contracts/") || strings.Contains(path, "/contract-approvals/")) {
						expectedTag = "Internship agreements"
					}
				}
				if strings.HasSuffix(path, "/signup/status") || (strings.HasSuffix(path, "/signup") && (method == "get" || method == "put")) {
					expectedTag = "Signup review"
				}
				var operation struct {
					Tags []string `json:"tags"`
				}
				if err := json.Unmarshal(raw, &operation); err != nil {
					t.Fatal(err)
				}
				expectedTags := []string{expectedTag}
				if path == "/job-seekers/opportunities/{id}/applications" && method == "post" {
					expectedTags = append(expectedTags, "Job applications")
				}
				if !slices.Equal(operation.Tags, expectedTags) {
					t.Fatalf("incorrect Swagger group for %s: %v", path, operation.Tags)
				}
			}
		}
	})

	t.Run("internship workflow", func(t *testing.T) {
		for _, operation := range []struct{ path, method, tag string }{
			{"/employer/internship-postings/preview", "post", "Internship postings"},
			{"/employer/internship-postings", "post", "Internship postings"},
			{"/employer/internship-postings/{id}/enrollments", "get", "Internship courses"},
			{"/contracts/{id}/internship-signature", "put", "Internship agreements"},
			{"/contracts/{id}/internship-partial-completion", "put", "Internship completion"},
			{"/job-seekers/internships/{id}/learning", "get", "Internship learning"},
			{"/contracts/{id}/internship-certificate", "get", "Internship completion"},
		} {
			var entry struct {
				Tags     []string              `json:"tags"`
				Security []map[string][]string `json:"security"`
			}
			if err := json.Unmarshal(spec.Paths[operation.path][operation.method], &entry); err != nil {
				t.Fatalf("missing internship endpoint %s %s: %v", operation.method, operation.path, err)
			}
			if !slices.Contains(entry.Tags, operation.tag) || len(entry.Security) != 1 || entry.Security[0]["BearerAuth"] == nil {
				t.Fatalf("incomplete internship contract for %s %s: %+v", operation.method, operation.path, entry)
			}
		}
	})

	t.Run("internship settlement response variants", func(t *testing.T) {
		var operation struct {
			Variants map[string]struct {
				Ref string `json:"$ref"`
			} `json:"x-response-variants"`
		}
		if err := json.Unmarshal(spec.Paths["/admin/contracts/{id}/settlement"]["post"], &operation); err != nil {
			t.Fatal(err)
		}
		for field, name := range map[string]string{
			"installment_id": "AgreementInstallment", "change_request_id": "AgreementChangeRequest", "default": "AgreementSettlement",
		} {
			if operation.Variants[field].Ref != "#/definitions/entities."+name {
				t.Fatalf("incorrect response schema for %s: %+v", field, operation.Variants)
			}
		}
	})

	t.Run("admin endpoints", func(t *testing.T) {
		for path, method := range map[string]string{"/admin/login": "post", "/admin/signup-correction-fields": "get", "/admin/job-seekers": "get", "/admin/job-seekers/{id}": "get", "/admin/job-seekers/{id}/documents/video": "get", "/admin/job-seekers/{id}/review": "post", "/admin/parents": "get", "/admin/parents/{id}": "get", "/admin/parents/{id}/documents/{kind}": "get", "/admin/parents/{id}/review": "post",
			"/admin/employers": "get", "/admin/employers/{id}": "get",
			"/admin/employers/{id}/documents/{kind}": "get", "/admin/employers/{id}/review": "post",
		} {
			var operation struct {
				Security []map[string][]string `json:"security"`
			}
			if err := json.Unmarshal(spec.Paths[path][method], &operation); err != nil {
				t.Fatalf("missing admin endpoint %s: %v", path, err)
			}
			if path != "/admin/login" && (len(operation.Security) != 1 || operation.Security[0]["BearerAuth"] == nil) {
				t.Fatalf("admin security missing: %s", path)
			}
		}
	})

	t.Run("job seeker signup", func(t *testing.T) {
		for path, method := range map[string]string{"/job-seekers/signup-options": "get", "/job-seekers/otp": "post", "/job-seekers/signup": "post", "/job-seekers/verify-otp": "post", "/job-seekers/login": "post", "/job-seekers/me": "get", "/job-seekers/logout": "post"} {
			if spec.Paths[path][method] == nil {
				t.Fatalf("missing documented endpoint %s %s", method, path)
			}
		}
		if len(spec.Definitions["enums.Interest"].Enum) != 10 {
			t.Fatal("all interest choices must be documented")
		}
		var seekerSignup struct {
			Consumes   []string `json:"consumes"`
			Parameters []struct {
				Name             string `json:"name"`
				In               string `json:"in"`
				Type             string `json:"type"`
				Required         bool   `json:"required"`
				CollectionFormat string `json:"collectionFormat"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(spec.Paths["/job-seekers/signup"]["post"], &seekerSignup); err != nil {
			t.Fatal(err)
		}
		if len(seekerSignup.Consumes) != 1 || seekerSignup.Consumes[0] != "multipart/form-data" || len(seekerSignup.Parameters) != 16 {
			t.Fatal("job seeker signup must accept the profile and required documents in one multipart submission")
		}
		for _, p := range seekerSignup.Parameters {
			if p.In != "formData" || !p.Required {
				t.Fatalf("missing required form field %s", p.Name)
			}
			if (p.Name == "verification_video" || p.Name == "identity_document") && p.Type != "file" {
				t.Fatalf("%s must be a file", p.Name)
			}
			if p.Name == "interests" && p.CollectionFormat != "multi" {
				t.Fatal("interests must support repeated fields")
			}
		}
		if spec.Paths["/job-seekers/documents/video"]["get"] == nil {
			t.Fatal("missing private job seeker video route")
		}
	})

	t.Run("account security", func(t *testing.T) {
		for path, method := range map[string]string{
			"/job-seekers/phone-change": "post", "/job-seekers/phone-change/verify": "post", "/job-seekers/me": "delete",
			"/job-seekers/parent-approval/request": "get", "/parents/me": "get", "/parents/children": "get",
			"/parents/connection-requests": "get", "/parents/connection-requests/{job_seeker_id}/decision": "post", "/parents/logout": "post",
		} {
			var operation struct {
				Security []map[string][]string `json:"security"`
			}
			if err := json.Unmarshal(spec.Paths[path][method], &operation); err != nil {
				t.Fatal(err)
			}
			if len(operation.Security) != 1 || operation.Security[0]["BearerAuth"] == nil {
				t.Fatalf("missing bearer security for %s %s", method, path)
			}
		}
	})

	t.Run("parent onboarding", func(t *testing.T) {
		if spec.Paths["/job-seekers/parent-approval"] != nil {
			t.Fatal("combined parent approval endpoint still documented")
		}
		phoneRequired := spec.Definitions["general.RegisteredParentRequest"].Required
		if len(phoneRequired) != 1 || phoneRequired[0] != "phone" {
			t.Fatal("registered parent should require only phone")
		}
		verificationRequired := spec.Definitions["general.ParentVerifyOTPRequest"].Required
		if len(verificationRequired) != 2 || strings.Join(verificationRequired, ",") != "otp,phone" {
			t.Fatal("parent verification must require phone and OTP")
		}
		for _, path := range []string{
			"/job-seekers/parent-approval/registered", "/job-seekers/parent-approval/invite", "/parents/invitations/validate",
			"/parents/signup", "/parents/otp", "/parents/verify-otp", "/parents/login", "/parents/forgot-password", "/parents/reset-password",
		} {
			if spec.Paths[path]["post"] == nil {
				t.Fatalf("missing parent endpoint %s", path)
			}
		}
		var parentSignup struct {
			Parameters []struct {
				Name     string `json:"name"`
				Required bool   `json:"required"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(spec.Paths["/parents/signup"]["post"], &parentSignup); err != nil {
			t.Fatal(err)
		}
		if len(parentSignup.Parameters) != 6 {
			t.Fatal("parent signup must have exactly six fields")
		}
		for _, p := range parentSignup.Parameters {
			if !p.Required || p.Name == "first_name" || p.Name == "last_name" || p.Name == "phone" {
				t.Fatal("parent signup must use the saved identity and require all form fields")
			}
		}
	})

	t.Run("individual employers", func(t *testing.T) {
		var employerSignup struct {
			Consumes   []string `json:"consumes"`
			Parameters []struct {
				Name     string `json:"name"`
				In       string `json:"in"`
				Type     string `json:"type"`
				Required bool   `json:"required"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(spec.Paths["/individual-employers/signup"]["post"], &employerSignup); err != nil {
			t.Fatal(err)
		}
		if len(employerSignup.Consumes) != 1 || employerSignup.Consumes[0] != "multipart/form-data" {
			t.Fatal("employer signup must be one multipart request")
		}
		files := map[string]bool{}
		for _, param := range employerSignup.Parameters {
			if param.Name == "otp" || param.Name == "confirm_password" || param.Name == "accept_terms" {
				t.Fatal("signup must not require OTP or frontend-only fields")
			}
			if param.Type == "file" {
				files[param.Name] = param.Required
			}
		}
		if len(files) != 3 || !files["identity_document"] || !files["verification_video"] || files["business_license"] {
			t.Fatal("employer document requirements are incorrect")
		}
		for path, method := range map[string]string{"/individual-employers/signup-options": "get", "/individual-employers/otp": "post", "/individual-employers/verify-otp": "post", "/individual-employers/login": "post", "/individual-employers/logout": "post", "/individual-employers/me": "get", "/individual-employers/documents/{kind}": "get"} {
			if spec.Paths[path][method] == nil {
				t.Fatalf("missing employer route %s", path)
			}
		}
	})

	t.Run("legal employers", func(t *testing.T) {
		var legalSignup struct {
			Consumes   []string `json:"consumes"`
			Parameters []struct {
				Name             string `json:"name"`
				Type             string `json:"type"`
				Required         bool   `json:"required"`
				CollectionFormat string `json:"collectionFormat"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(spec.Paths["/legal-employers/signup"]["post"], &legalSignup); err != nil {
			t.Fatal(err)
		}
		if len(legalSignup.Consumes) != 1 || legalSignup.Consumes[0] != "multipart/form-data" {
			t.Fatal("legal signup must accept multipart")
		}
		legalFiles := map[string]bool{}
		multiActivities := false
		for _, param := range legalSignup.Parameters {
			if param.Name == "otp" || param.Name == "confirm_password" || param.Name == "accept_terms" {
				t.Fatal("legal signup exposes frontend-only fields or OTP")
			}
			if param.Type == "file" {
				legalFiles[param.Name] = param.Required
			}
			if param.Name == "activities" {
				multiActivities = param.Type == "array" && param.Required && param.CollectionFormat == "multi"
			}
		}
		if len(legalFiles) != 5 || !legalFiles["establishment_document"] || !legalFiles["identity_document"] || !legalFiles["verification_video"] || legalFiles["activity_license"] || legalFiles["authorization_document"] {
			t.Fatal("incorrect legal document contract")
		}
		if !multiActivities {
			t.Fatal("legal activities must accept multiple form values")
		}
		for path, method := range map[string]string{"/legal-employers/signup-options": "get", "/legal-employers/otp": "post", "/legal-employers/verify-otp": "post", "/legal-employers/login": "post", "/legal-employers/logout": "post", "/legal-employers/me": "get", "/legal-employers/documents/{kind}": "get"} {
			if spec.Paths[path][method] == nil {
				t.Fatalf("missing legal route %s", path)
			}
		}
	})
}

func TestSwaggerSignupCorrectionContract(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))

	type schema struct {
		Ref        string                     `json:"$ref"`
		Enum       []string                   `json:"enum"`
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	type operation struct {
		Consumes    []string              `json:"consumes"`
		Security    []map[string][]string `json:"security"`
		Description string                `json:"description"`
		Parameters  []struct {
			Name     string          `json:"name"`
			In       string          `json:"in"`
			Type     string          `json:"type"`
			Required bool            `json:"required"`
			Minimum  *int            `json:"minimum"`
			Maximum  *int            `json:"maximum"`
			Example  json.RawMessage `json:"example"`
			Schema   schema          `json:"schema"`
		} `json:"parameters"`
		Responses map[string]struct {
			Schema schema `json:"schema"`
		} `json:"responses"`
	}
	var spec struct {
		Definitions         map[string]schema               `json:"definitions"`
		Paths               map[string]map[string]operation `json:"paths"`
		SecurityDefinitions map[string]struct {
			Name string `json:"name"`
			In   string `json:"in"`
		} `json:"securityDefinitions"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &spec); response.Code != http.StatusOK || err != nil {
		t.Fatalf("Swagger document returned %d: %v", response.Code, err)
	}

	tracking := spec.SecurityDefinitions["SignupTrackingCode"]
	if tracking.Name != "X-Signup-Tracking-Code" || tracking.In != "header" {
		t.Fatalf("tracking authentication: %+v", tracking)
	}
	statusProperty := spec.Definitions["valueobjects.SignupReviewStatus"].Properties["status"]
	var status schema
	if err := json.Unmarshal(statusProperty, &status); err != nil ||
		!slices.Equal(status.Enum, []string{"pending", "needs_correction", "approved", "rejected"}) {
		t.Fatalf("signup status schema: %s (%v)", statusProperty, err)
	}

	roles := map[string]enums.AccountRole{
		"job-seekers": enums.RoleJobSeeker, "parents": enums.RoleParent,
		"individual-employers": enums.RoleIndividualEmployer, "legal-employers": enums.RoleLegalEmployer,
	}
	for group, role := range roles {
		t.Run(group, func(t *testing.T) {
			base := "/" + group
			otpResponse := spec.Paths[base+"/verify-otp"]["post"].Responses["201"].Schema.Ref
			if spec.Definitions[strings.TrimPrefix(otpResponse, "#/definitions/")].Properties["tracking_code"] == nil {
				t.Fatalf("missing verification tracking code on %s", base)
			}
			tracking := spec.Paths[base+"/signup/status"]["get"]
			if len(tracking.Security) != 2 || tracking.Security[0]["BearerAuth"] == nil || tracking.Security[1]["SignupTrackingCode"] == nil {
				t.Fatalf("expected bearer or tracking-code security, got %v", tracking.Security)
			}
			get := spec.Paths[base+"/signup"]["get"]
			put := spec.Paths[base+"/signup"]["put"]
			for _, op := range []operation{get, put} {
				if len(op.Security) != 1 || op.Security[0]["BearerAuth"] == nil || op.Responses["200"].Schema.Ref == "" {
					t.Fatalf("missing protected form contract: %+v", op)
				}
			}
			if !slices.Equal(put.Consumes, []string{"multipart/form-data"}) {
				t.Fatalf("expected multipart correction on %s", base)
			}
			expected := make(map[string]string)
			for _, param := range spec.Paths[base+"/signup"]["post"].Parameters {
				expected[param.Name] = param.Type
			}
			if role == enums.RoleParent {
				expected["first_name"], expected["last_name"], expected["phone"] = "string", "string", "string"
			}
			for _, param := range put.Parameters {
				if param.In != "formData" {
					t.Fatalf("non-multipart parameter %s", param.Name)
				}
				switch param.Name {
				case "correction_attempts":
					if !param.Required || param.Type != "integer" || param.Minimum == nil || *param.Minimum != 0 ||
						param.Maximum == nil || *param.Maximum != valueobjects.MaxSignupCorrections-1 {
						t.Fatalf("incorrect correction count constraints: %+v", param)
					}
				case "data":
					var example string
					if param.Required || param.Type != "string" || json.Unmarshal(param.Example, &example) != nil || !json.Valid([]byte(example)) {
						t.Fatalf("incorrect JSON data example: %+v", param)
					}
				default:
					if param.Required || expected[param.Name] != param.Type {
						t.Fatalf("unexpected correction field %s for %s", param.Name, base)
					}
					delete(expected, param.Name)
				}
			}
			if len(expected) != 0 {
				t.Fatalf("missing signup fields on PUT %s: %v", base, expected)
			}
			for _, code := range []string{"400", "401", "409", "413", "503"} {
				if put.Responses[code].Schema.Ref == "" {
					t.Fatalf("missing response %s", code)
				}
			}
		})
	}

	request := spec.Definitions["general.AdminReviewRequest"]
	var decision schema
	if err := json.Unmarshal(request.Properties["status"], &decision); err != nil ||
		!slices.Equal(decision.Enum, []string{"approved", "rejected"}) ||
		!slices.Equal(request.Required, []string{"status"}) || request.Properties["approved"] != nil {
		t.Fatalf("incorrect admin review request: %+v (%v)", request, err)
	}
	for _, group := range []string{"job-seekers", "parents", "employers"} {
		op := spec.Paths["/admin/"+group+"/{id}/review"]["post"]
		ref := op.Responses["200"].Schema.Ref
		result := spec.Definitions[strings.TrimPrefix(ref, "#/definitions/")]
		for _, property := range []string{"data", "message", "status"} {
			if result.Properties[property] == nil {
				t.Fatalf("admin %s response is missing %s", group, property)
			}
		}
		if len(result.Required) != 0 {
			t.Fatalf("missing final rejection shape for %s", group)
		}
		if group == "job-seekers" {
			if result.Properties["correction_history"] == nil {
				t.Fatal("final job seeker rejection is missing correction_history")
			}
		} else if !strings.Contains(op.Description, `{"status":"rejected"}`) {
			t.Fatalf("missing final rejection example for %s", group)
		}
	}
}
