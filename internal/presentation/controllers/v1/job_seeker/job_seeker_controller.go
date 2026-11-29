package jobseeker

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

type JobSeekerController struct{ service usecase.JobSeekerService }

func NewJobSeekerController(service usecase.JobSeekerService) *JobSeekerController {
	return &JobSeekerController{service: service}
}

// Options godoc
// @Summary Get signup choices
// @Description Fetch the predefined Persian cities, interests, and genders before signup.
// @Tags Job seekers
// @Produce json
// @Success 200 {object} SignupOptionsResponse
// @Router /job-seekers/signup-options [get]
func (c *JobSeekerController) Options(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, SignupOptionsResponse{Cities: enums.Cities(), Interests: enums.Interests(), Genders: []enums.Gender{enums.GenderFemale, enums.GenderMale}})
}

// RequestOTP godoc
// @Summary Resend signup OTP
// @Description Requires a pending validated signup submitted within the past 30 minutes. Resends a real SMS. Code expires in 300 seconds; wait 60 seconds before requesting another. Each code allows five failed verification attempts.
// @Tags Job seekers
// @Accept json
// @Produce json
// @Param request body shared.ResendOTPRequest true "Your mobile number"
// @Success 202 {object} shared.OTPResponse
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 409 {object} controllers.ErrorResponse
// @Failure 429 {object} controllers.ErrorResponse
// @Header 429 {string} Retry-After "Seconds until retry"
// @Failure 500 {object} controllers.ErrorResponse
// @Failure 503 {object} controllers.ErrorResponse
// @Router /job-seekers/otp [post]
func (c *JobSeekerController) RequestOTP(ctx *gin.Context) {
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
// @Summary Start signup and automatically send OTP
// @Description Submit the complete profile, password, and private identity image and video before OTP is sent. The total request limit is 56 MiB. Pending signup lasts 30 minutes; then verify the received OTP. Birth date is Jalali. Job seeker age must be between 15 and 22 years inclusive. Password must be 8-72 bytes.
// @Tags Job seekers
// @Accept multipart/form-data
// @Produce json
// @Param first_name formData string true "First name"
// @Param last_name formData string true "Last name"
// @Param national_code formData string true "Ten-digit national code"
// @Param province formData string true "Province from GET /v1/provinces"
// @Param city formData string true "City matching the selected province"
// @Param address formData string true "Address"
// @Param postal_code formData string true "Ten-digit postal code"
// @Param birth_year formData int true "Jalali birth year"
// @Param birth_month formData int true "Jalali birth month"
// @Param birth_day formData int true "Jalali birth day"
// @Param gender formData string true "Gender" Enums(female,male)
// @Param interests formData []string true "One to ten unique interests from signup-options" collectionFormat(multi)
// @Param phone formData string true "Phone number"
// @Param password formData string true "Password (8-72 bytes)"
// @Param identity_document formData file true "First page of birth certificate (PNG/JPEG, <=5 MiB)"
// @Param verification_video formData file true "Verification video (MP4/MOV/WebM, 1-20 seconds, <=50 MiB)"
// @Success 202 {object} shared.OTPResponse
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 409 {object} controllers.ErrorResponse
// @Failure 413 {object} controllers.ErrorResponse
// @Failure 429 {object} controllers.ErrorResponse
// @Failure 500 {object} controllers.ErrorResponse
// @Failure 503 {object} controllers.ErrorResponse
// @Router /job-seekers/signup [post]
func (c *JobSeekerController) Signup(ctx *gin.Context) {
	if !shared.ReceiveMultipart(ctx, 56*1024*1024) {
		return
	}
	defer ctx.Request.MultipartForm.RemoveAll()
	var request JobSeekerSignupRequest
	if err := controllers.ReceiveBody(ctx, &request); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidForm")
		return
	}
	files := &shared.MultipartFiles{}
	defer files.Close()
	video, err := files.Open(ctx, "verification_video", true)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	identity, err := files.Open(ctx, "identity_document", true)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	in := request.input()
	in.IdentityDocument = *identity
	in.VerificationVideo = *video
	requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Minute)
	defer cancel()
	if err := c.service.Signup(requestCtx, in); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusAccepted, shared.OTPResponse{Message: controllers.Translate(ctx, "successMessage.signupOTP"), ExpiresIn: 300, ResendAfter: 60})
}

// VideoURL godoc
// @Summary Get a private download link for your own verification video
// @Tags Job seekers
// @Security BearerAuth
// @Produce json
// @Success 200 {object} shared.DocumentURLResponse
// @Failure 400,401,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/documents/video [get]
func (c *JobSeekerController) VideoURL(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	link, err := c.service.VideoURL(ctx.Request.Context(), seeker.ID)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, shared.DocumentURLResponse{URL: link, ExpiresIn: 300})
}

// VerifyOTP godoc
// @Summary Verify OTP and complete signup
// @Description Creates the account from the stored validated profile and consumes the OTP atomically. Use the same phone number as signup. After success, login with your phone and password to obtain a JWT.
// @Tags Job seekers
// @Accept json
// @Produce json
// @Param request body shared.VerifyOTPRequest true "Phone and received code"
// @Success 201 {object} SignupResponse
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 409 {object} controllers.ErrorResponse
// @Failure 500 {object} controllers.ErrorResponse
// @Router /job-seekers/verify-otp [post]
func (c *JobSeekerController) VerifyOTP(ctx *gin.Context) {
	var in shared.VerifyOTPRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	seeker, err := c.service.VerifyOTP(ctx.Request.Context(), in.Input())
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusCreated, SignupResponse{TrackingCode: seeker.TrackingCode, Data: IdentityFromJobSeeker(seeker)})
}
