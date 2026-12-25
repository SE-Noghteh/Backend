package shared

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type SignupReviewController struct {
	service usecase.SignupReviewService
}

func NewSignupReviewController(service usecase.SignupReviewService) *SignupReviewController {
	return &SignupReviewController{service: service}
}

// Status godoc
// @Summary Track signup review and correction opportunities
// @Description In Authorize, enter the tracking_code from verify-otp under SignupTrackingCode, or use BearerAuth after login. The tracking header takes precedence when both credentials are sent.
// @Description Pending covers the first submission, a resubmission awaiting review and a minor awaiting required approval. An interim rejection returns needs_correction. Approval returns approved. Rejection of the fifth corrected submission deletes the account. The tracking code still returns rejected with the final issues and zero opportunities. Correction history includes the feedback from earlier rejected submissions.
// @Tags Signup review
// @Produce json
// @Security BearerAuth
// @Security SignupTrackingCode
// @Success 200 {object} valueobjects.SignupReviewStatus
// @Failure 401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/signup/status [get]
// @Router /parents/signup/status [get]
// @Router /individual-employers/signup/status [get]
// @Router /legal-employers/signup/status [get]
func (c *SignupReviewController) Status(role enums.AccountRole) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		token, _ := middleware.BearerToken(ctx)
		code := strings.TrimSpace(ctx.GetHeader("X-Signup-Tracking-Code"))
		result, err := c.service.Status(ctx.Request.Context(), role, token, code)
		if err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		controllers.RespondJSON(ctx, http.StatusOK, result)
	}
}

// Form godoc
// @Summary Read the account's signup form with temporary document URLs
// @Description Returns the current form and tracking status for the signed-in account. Data contains the role's saved profile and verified phone. Birth dates are returned as Jalali YYYY/MM/DD. Invitation codes are used during initial signup. Document URLs are keyed by multipart field name and expire after five minutes. Passwords are write-only.
// @Tags Signup review
// @Security BearerAuth
// @Produce json
// @Success 200 {object} usecase.SignupForm
// @Failure 401,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/signup [get]
// @Router /parents/signup [get]
// @Router /individual-employers/signup [get]
// @Router /legal-employers/signup [get]
func (c *SignupReviewController) Form(role enums.AccountRole) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		token, ok := middleware.BearerToken(ctx)
		if !ok {
			controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
			return
		}
		result, err := c.service.Form(ctx.Request.Context(), role, token)
		if err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		controllers.RespondJSON(ctx, http.StatusOK, result)
	}
}

// ResubmitJobSeeker godoc
// @Summary Correct the job seeker signup and return it to admin review
// @Description Call with the account token in needs_correction. Copy correction_attempts from GET signup. Send at least one changed field or replacement file. Omitted fields and files keep their saved values.
// @Description To change the Jalali birth date, send birth_year, birth_month and birth_day together. Repeat the interests form field for each selected value.
// @Description Password must be 8–72 bytes. Changing it requires login again. If included, phone must match the verified number. Maximum multipart request size: 56 MiB.
// @Tags Signup review
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param correction_attempts formData int true "Correction count on the form, before this submission" minimum(0) maximum(4)
// @Param data formData string false "Optional JSON patch for existing clients, up to 64 KiB. Use each field in only one place." example({"last_name":"Ahmadi"})
// @Param first_name formData string false "First name"
// @Param last_name formData string false "Last name"
// @Param national_code formData string false "Ten-digit national code"
// @Param province formData string false "Province from GET /v1/provinces"
// @Param city formData string false "City matching the selected province"
// @Param address formData string false "Address"
// @Param postal_code formData string false "Ten-digit postal code"
// @Param birth_year formData int false "Jalali birth year"
// @Param birth_month formData int false "Jalali birth month"
// @Param birth_day formData int false "Jalali birth day"
// @Param gender formData string false "Gender" Enums(female,male)
// @Param interests formData []string false "One to ten unique interests from signup-options" collectionFormat(multi)
// @Param phone formData string false "Current verified phone, if included in the form"
// @Param password formData string false "Password (8-72 bytes)"
// @Param identity_document formData file false "First page of birth certificate (PNG/JPEG, <=5 MiB)"
// @Param verification_video formData file false "Verification video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Success 200 {object} valueobjects.SignupReviewStatus "Pending review, with correction_attempts incremented"
// @Failure 400 {object} controllers.ErrorResponse "Invalid fields, files, multipart data or empty correction"
// @Failure 401 {object} controllers.ErrorResponse "Missing, invalid or expired account token"
// @Failure 409 {object} controllers.ErrorResponse "Stale correction count, wrong signup status or duplicate identity"
// @Failure 413 {object} controllers.ErrorResponse "Multipart body exceeds the role limit"
// @Failure 500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/signup [put]
func (c *SignupReviewController) ResubmitJobSeeker() gin.HandlerFunc {
	return c.resubmit(enums.RoleJobSeeker, 56*1024*1024)
}

// ResubmitParent godoc
// @Summary Correct the parent signup and return it to admin review
// @Description Call with the account token in needs_correction. Copy correction_attempts from GET signup. Send at least one changed field or replacement file. Omitted fields and files keep their saved values.
// @Description Relationship accepts father, mother or guardian.
// @Description Password must be 8–72 bytes. Changing it requires login again. If included, phone must match the verified number. Maximum multipart request size: 56 MiB.
// @Tags Signup review
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param correction_attempts formData int true "Correction count on the form, before this submission" minimum(0) maximum(4)
// @Param data formData string false "Optional JSON patch for existing clients, up to 64 KiB. Use each field in only one place." example({"relationship":"guardian"})
// @Param code formData string false "Original invitation field, accepted for form compatibility. Account authorization comes from BearerAuth."
// @Param relationship formData string false "Relationship" Enums(father,mother,guardian)
// @Param password formData string false "Password (8-72 bytes)"
// @Param consent_accepted formData bool false "Existing consent. If sent, must be true."
// @Param identity_document formData file false "First page of parent identity document (PNG/JPEG, <=5 MiB)"
// @Param consent_video formData file false "Parent consent video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Param first_name formData string false "First name saved from the invitation"
// @Param last_name formData string false "Last name saved from the invitation"
// @Param phone formData string false "Current verified phone, if included in the form"
// @Success 200 {object} valueobjects.SignupReviewStatus "Pending review, with correction_attempts incremented"
// @Failure 400 {object} controllers.ErrorResponse "Invalid fields, files, multipart data or empty correction"
// @Failure 401 {object} controllers.ErrorResponse "Missing, invalid or expired account token"
// @Failure 409 {object} controllers.ErrorResponse "Stale correction count, wrong signup status or duplicate identity"
// @Failure 413 {object} controllers.ErrorResponse "Multipart body exceeds the role limit"
// @Failure 500,503 {object} controllers.ErrorResponse
// @Router /parents/signup [put]
func (c *SignupReviewController) ResubmitParent() gin.HandlerFunc {
	return c.resubmit(enums.RoleParent, 56*1024*1024)
}

// ResubmitIndividualEmployer godoc
// @Summary Correct the individual employer signup and return it to admin review
// @Description Call with the account token in needs_correction. Copy correction_attempts from GET signup. Send at least one changed field or replacement file. Omitted fields and files keep their saved values.
// @Description To change the Jalali birth date, send birth_year, birth_month and birth_day together. Set business_name, business_activity, website, email or business_license to JSON null in data to clear it.
// @Description Password must be 12–72 bytes and contain uppercase, lowercase, a digit and a symbol. Changing it requires login again. If included, phone must match the verified number. Maximum multipart request size: 61 MiB.
// @Tags Signup review
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param correction_attempts formData int true "Correction count on the form, before this submission" minimum(0) maximum(4)
// @Param data formData string false "Optional JSON patch for existing clients, up to 64 KiB. Use each field in only one place." example({"business_name":"Studio"})
// @Param first_name formData string false "First name"
// @Param last_name formData string false "Last name"
// @Param father_name formData string false "Father name"
// @Param national_code formData string false "Ten-digit national code with valid checksum"
// @Param gender formData string false "Gender" Enums(female,male)
// @Param birth_year formData int false "Jalali year"
// @Param birth_month formData int false "Jalali month"
// @Param birth_day formData int false "Jalali day"
// @Param province formData string false "Province from signup-options"
// @Param city formData string false "City belonging to selected province"
// @Param address formData string false "Full residence address"
// @Param postal_code formData string false "Ten-digit postal code"
// @Param business_name formData string false "Business or trade name"
// @Param business_activity formData string false "Business activity"
// @Param website formData string false "HTTP or HTTPS website/social page URL"
// @Param has_legal_guardian formData bool false "Has legal guardian"
// @Param phone formData string false "Current verified phone, if included in the form"
// @Param email formData string false "Email address"
// @Param password formData string false "Password (12-72 bytes)"
// @Param identity_document formData file false "First page of identity document (PDF/PNG/JPEG, <=5 MiB)"
// @Param business_license formData file false "Optional business license (PDF/PNG/JPEG, <=5 MiB)"
// @Param verification_video formData file false "Identity video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Success 200 {object} valueobjects.SignupReviewStatus "Pending review, with correction_attempts incremented"
// @Failure 400 {object} controllers.ErrorResponse "Invalid fields, files, multipart data or empty correction"
// @Failure 401 {object} controllers.ErrorResponse "Missing, invalid or expired account token"
// @Failure 409 {object} controllers.ErrorResponse "Stale correction count, wrong signup status or duplicate identity"
// @Failure 413 {object} controllers.ErrorResponse "Multipart body exceeds the role limit"
// @Failure 500,503 {object} controllers.ErrorResponse
// @Router /individual-employers/signup [put]
func (c *SignupReviewController) ResubmitIndividualEmployer() gin.HandlerFunc {
	return c.resubmit(enums.RoleIndividualEmployer, 61*1024*1024)
}

// ResubmitLegalEmployer godoc
// @Summary Correct the legal employer signup and return it to admin review
// @Description Call with the account token in needs_correction. Copy correction_attempts from GET signup. Send at least one changed field or replacement file. Omitted fields and files keep their saved values.
// @Description Repeat the activities form field for each selected value. Set website, email or an optional license or authorization document to JSON null in data to clear it. Conditional documents must be present after the change.
// @Description Password must be 12–72 bytes and contain uppercase, lowercase, a digit and a symbol. Changing it requires login again. If included, phone must match the verified number. Maximum multipart request size: 76 MiB.
// @Tags Signup review
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param correction_attempts formData int true "Correction count on the form, before this submission" minimum(0) maximum(4)
// @Param data formData string false "Optional JSON patch for existing clients, up to 64 KiB. Use each field in only one place." example({"company_name":"Studio"})
// @Param company_name formData string false "Registered company or organization name"
// @Param legal_entity_type formData string false "Legal entity type" Enums(limited_liability,private_joint_stock,public_joint_stock,cooperative,institution,organization)
// @Param company_national_id formData string false "Eleven-digit company national identifier"
// @Param registration_number formData string false "Registration number (1-30 digits)"
// @Param economic_code formData string false "Twelve-digit economic code"
// @Param province formData string false "Province from signup-options"
// @Param city formData string false "City belonging to selected province"
// @Param address formData string false "Registered office address"
// @Param postal_code formData string false "Ten-digit postal code"
// @Param representative_first_name formData string false "Representative first name"
// @Param representative_last_name formData string false "Representative last name"
// @Param representative_position formData string false "Representative authority; attorney requires authorization_document" Enums(ceo,authorized_signatory,attorney)
// @Param representative_gender formData string false "Representative gender" Enums(female,male)
// @Param representative_national_code formData string false "Representative ten-digit national code with valid checksum"
// @Param has_tax_file formData bool false "Organization has a tax file"
// @Param activities formData []string false "Select 1-10 distinct activity areas from signup-options; repeat this form key for each choice" collectionFormat(multi)
// @Param website formData string false "HTTP or HTTPS website/social page URL"
// @Param requires_activity_license formData bool false "Whether the organization's activity requires a license; requires activity_license when true"
// @Param phone formData string false "Current verified phone, if included in the form"
// @Param email formData string false "Email address"
// @Param password formData string false "Password: 12-72 bytes, uppercase, lowercase, digit and symbol"
// @Param establishment_document formData file false "Establishment notice or official gazette (PDF/PNG/JPEG, <=5 MiB)"
// @Param identity_document formData file false "Representative first page of identity document (PDF/PNG/JPEG, <=5 MiB)"
// @Param activity_license formData file false "License; required when requires_activity_license=true (PDF/PNG/JPEG, <=5 MiB)"
// @Param authorization_document formData file false "Power of attorney; required for attorney position (PDF/PNG/JPEG, <=5 MiB)"
// @Param verification_video formData file false "Representative identity video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Success 200 {object} valueobjects.SignupReviewStatus "Pending review, with correction_attempts incremented"
// @Failure 400 {object} controllers.ErrorResponse "Invalid fields, files, multipart data or empty correction"
// @Failure 401 {object} controllers.ErrorResponse "Missing, invalid or expired account token"
// @Failure 409 {object} controllers.ErrorResponse "Stale correction count, wrong signup status or duplicate identity"
// @Failure 413 {object} controllers.ErrorResponse "Multipart body exceeds the role limit"
// @Failure 500,503 {object} controllers.ErrorResponse
// @Router /legal-employers/signup [put]
func (c *SignupReviewController) ResubmitLegalEmployer() gin.HandlerFunc {
	return c.resubmit(enums.RoleLegalEmployer, 76*1024*1024)
}

func (c *SignupReviewController) resubmit(role enums.AccountRole, maxBytes int64) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		token, ok := middleware.BearerToken(ctx)
		if !ok {
			controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
			return
		}
		if !ReceiveMultipart(ctx, maxBytes) {
			return
		}
		form := ctx.Request.MultipartForm
		defer form.RemoveAll()
		attempts := form.Value["correction_attempts"]
		if len(attempts) != 1 {
			controllers.RespondError(ctx, domainerrors.ErrInvalidSignup)
			return
		}
		attempt, err := strconv.Atoi(attempts[0])
		if err != nil || attempt < 0 || attempt >= valueobjects.MaxSignupCorrections {
			controllers.RespondError(ctx, domainerrors.ErrInvalidSignup)
			return
		}
		data, err := signupCorrectionData(role, form.Value)
		if err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		in := usecase.SignupCorrection{ExpectedAttempt: attempt, Data: data, Files: make(map[string]*ports.UploadFile)}
		files := &MultipartFiles{}
		defer files.Close()
		for field := range form.File {
			file, err := files.Open(ctx, field, true)
			if err != nil {
				controllers.RespondError(ctx, err)
				return
			}
			in.Files[field] = file
		}
		requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Minute)
		defer cancel()
		result, err := c.service.Resubmit(requestCtx, role, token, in)
		if err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		controllers.RespondJSON(ctx, http.StatusOK, result)
	}
}
