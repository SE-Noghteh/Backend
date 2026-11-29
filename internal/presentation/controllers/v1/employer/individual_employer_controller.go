package employer

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type IndividualEmployerController struct {
	service usecase.IndividualEmployerService
}

func NewIndividualEmployerController(service usecase.IndividualEmployerService) *IndividualEmployerController {
	return &IndividualEmployerController{service: service}
}

// Options godoc
// @Summary Get individual employer signup choices
// @Tags Individual employers
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /individual-employers/signup-options [get]
func (c *IndividualEmployerController) Options(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, gin.H{"provinces": enums.Provinces(), "cities_by_province": enums.CitiesByProvince(), "genders": enums.Genders()})
}

// RequestOTP godoc
// @Summary Resend individual employer verification OTP
// @Description Requires a complete pending signup submitted within the last 30 minutes. Signup sends the first code automatically. Resends a real SMS after a 60-second cooldown; the code expires in 5 minutes.
// @Tags Individual employers
// @Accept json
// @Produce json
// @Param request body shared.ResendOTPRequest true "Phone number"
// @Success 202 {object} shared.OTPResponse
// @Failure 400,409,429,500,503 {object} controllers.ErrorResponse
// @Router /individual-employers/otp [post]
func (c *IndividualEmployerController) RequestOTP(ctx *gin.Context) {
	var in shared.ResendOTPRequest
	if !shared.ReceiveJSON(ctx, &in) {
		return
	}
	if err := c.service.RequestOTP(ctx.Request.Context(), in.Phone); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusAccepted, shared.OTPResponse{Message: controllers.Translate(ctx, "successMessage.otpSent"), ExpiresIn: 300, ResendAfter: 60})
}

// Signup godoc
// @Summary Submit employer information and automatically send verification OTP
// @Description Validates and saves the complete multipart submission and private files, then sends OTP automatically. Returns 202; no employer account exists until verify-otp succeeds. Pending signup lasts 30 minutes. Business fields, email and business license are optional. Password requires 12-72 bytes with uppercase, lowercase, number, symbol. Documents: PDF/PNG/JPEG up to 5 MiB each. Video: MP4/MOV/WebM, 1-20 seconds, up to 50 MiB. Requires configured S3 and ffprobe.
// @Tags Individual employers
// @Accept multipart/form-data
// @Produce json
// @Param first_name formData string true "First name"
// @Param last_name formData string true "Last name"
// @Param father_name formData string true "Father name"
// @Param national_code formData string true "Ten-digit national code with valid checksum"
// @Param gender formData string true "Gender" Enums(female,male)
// @Param birth_year formData int true "Jalali year" default(1370)
// @Param birth_month formData int true "Jalali month" default(1)
// @Param birth_day formData int true "Jalali day" default(1)
// @Param province formData string true "Province from signup-options"
// @Param city formData string true "City belonging to selected province"
// @Param address formData string true "Full residence address"
// @Param postal_code formData string true "Ten-digit postal code"
// @Param business_name formData string false "Business or trade name"
// @Param business_activity formData string false "Business activity"
// @Param website formData string false "HTTP or HTTPS website/social page URL"
// @Param has_legal_guardian formData bool false "Has legal guardian" default(false)
// @Param phone formData string true "Phone to receive verification OTP"
// @Param email formData string false "Email address"
// @Param password formData string true "Password (12-72 bytes)"
// @Param identity_document formData file true "First page of identity document (PDF/PNG/JPEG, <=5 MiB)"
// @Param business_license formData file false "Optional business license (PDF/PNG/JPEG, <=5 MiB)"
// @Param verification_video formData file true "Identity video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Success 202 {object} shared.OTPResponse
// @Failure 400,409,413,429,500,503 {object} controllers.ErrorResponse
// @Router /individual-employers/signup [post]
func (c *IndividualEmployerController) Signup(ctx *gin.Context) {
	if !shared.ReceiveMultipart(ctx, 61*1024*1024) {
		return
	}
	defer ctx.Request.MultipartForm.RemoveAll()
	var request IndividualEmployerSignupRequest
	if err := controllers.ReceiveBody(ctx, &request); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidForm")
		return
	}
	in := request.input()
	files := &shared.MultipartFiles{}
	defer files.Close()
	identity, err := files.Open(ctx, "identity_document", true)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	video, err := files.Open(ctx, "verification_video", true)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	license, err := files.Open(ctx, "business_license", false)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	in.IdentityDocument, in.VerificationVideo, in.BusinessLicense = *identity, *video, license
	requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Minute)
	defer cancel()
	if err := c.service.Signup(requestCtx, in); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusAccepted, shared.OTPResponse{Message: controllers.Translate(ctx, "successMessage.employerSignupOTP"), ExpiresIn: 300, ResendAfter: 60})
}

// VerifyOTP godoc
// @Summary Verify individual employer and complete signup
// @Description Checks phone and code against the stored submission. Creates the shared employer and individual profile atomically and consumes the OTP. Does not require re-uploading files. Login is available after successful verification.
// @Tags Individual employers
// @Accept json
// @Produce json
// @Param request body shared.VerifyOTPRequest true "Phone and received OTP"
// @Success 201 {object} IndividualEmployerResponse
// @Failure 400,401,409,500 {object} controllers.ErrorResponse
// @Router /individual-employers/verify-otp [post]
func (c *IndividualEmployerController) VerifyOTP(ctx *gin.Context) {
	var in shared.VerifyOTPRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	employer, err := c.service.VerifyOTP(ctx.Request.Context(), in.Input())
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusCreated, IndividualEmployerResponse{TrackingCode: employer.TrackingCode, Data: IdentityFromIndividualEmployer(employer)})
}

// Login godoc
// @Summary Login individual employer using phone and password
// @Description Returns an individual_employer JWT; job seeker tokens cannot access employer endpoints. Five failed attempts in 15 minutes trigger lockout. Pending-review employers can login; document review is a separate administrative process.
// @Tags Individual employers
// @Accept json
// @Produce json
// @Param request body shared.LoginRequest true "Phone and password"
// @Success 200 {object} IndividualEmployerLoginResponse
// @Failure 400,401,429,500 {object} controllers.ErrorResponse
// @Router /individual-employers/login [post]
func (c *IndividualEmployerController) Login(ctx *gin.Context) {
	var in shared.LoginRequest
	if !shared.ReceiveJSON(ctx, &in) {
		return
	}
	result, err := c.service.Login(ctx.Request.Context(), in.Phone, in.Password)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, IndividualEmployerLoginResponse{AccessTokenResponse: shared.AccessTokenResponse{AccessToken: result.AccessToken.Value, TokenType: "Bearer", ExpiresAt: result.AccessToken.ExpiresAt}, Data: IdentityFromIndividualEmployer(result.Employer)})
}

func employerBearer(ctx *gin.Context) (string, bool) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		ctx.Header("WWW-Authenticate", "Bearer")
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.bearerRequired")
	}
	return token, ok
}

// Me godoc
// @Summary Get authenticated individual employer identity
// @Tags Individual employers
// @Security BearerAuth
// @Produce json
// @Success 200 {object} IndividualEmployerResponse
// @Failure 401,500 {object} controllers.ErrorResponse
// @Router /individual-employers/me [get]
func (c *IndividualEmployerController) Me(ctx *gin.Context) {
	token, ok := employerBearer(ctx)
	if !ok {
		return
	}
	employer, err := c.service.Authenticate(ctx.Request.Context(), token)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, IndividualEmployerResponse{Data: IdentityFromIndividualEmployer(employer)})
}

// Logout godoc
// @Summary Logout current individual employer token
// @Tags Individual employers
// @Security BearerAuth
// @Success 204 "Logged out"
// @Failure 401,500 {object} controllers.ErrorResponse
// @Router /individual-employers/logout [post]
func (c *IndividualEmployerController) Logout(ctx *gin.Context) {
	token, ok := employerBearer(ctx)
	if !ok {
		return
	}
	if err := c.service.Logout(ctx.Request.Context(), token); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondNoContent(ctx)
}

// DocumentURL godoc
// @Summary Get private download link for your own employer document
// @Description The signed link expires in five minutes. No public S3 URLs or credentials are exposed.
// @Tags Individual employers
// @Security BearerAuth
// @Produce json
// @Param kind path string true "Document kind" Enums(identity,business-license,video)
// @Success 200 {object} shared.DocumentURLResponse
// @Failure 400,401,500,503 {object} controllers.ErrorResponse
// @Router /individual-employers/documents/{kind} [get]
func (c *IndividualEmployerController) DocumentURL(ctx *gin.Context) {
	token, ok := employerBearer(ctx)
	if !ok {
		return
	}
	url, err := c.service.DocumentURL(ctx.Request.Context(), token, ctx.Param("kind"))
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, shared.DocumentURLResponse{URL: url, ExpiresIn: 300})
}
