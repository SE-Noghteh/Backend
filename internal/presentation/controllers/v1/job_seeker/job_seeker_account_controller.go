package jobseeker

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type PhoneChangeRequest struct {
	NewPhone string `json:"new_phone" binding:"required" example:"09129876543"`
} // @name general.PhoneChangeRequest

type VerifyPhoneChangeRequest struct {
	NewPhone string `json:"new_phone" binding:"required" example:"09129876543"`
	OTP      string `json:"otp" binding:"required" example:"123456"`
} // @name general.VerifyPhoneChangeRequest

type DeleteJobSeekerRequest struct {
	Password string `json:"password" binding:"required" example:"your-current-password"`
} // @name general.DeleteJobSeekerRequest

type DeleteJobSeekerResponse struct {
	Message string `json:"message" example:"Account deleted successfully"`
} // @name general.DeleteJobSeekerResponse

// RequestPhoneChange godoc
// @Summary Send an OTP to a new job seeker phone number
// @Description Requires login. Keeps the current number until verification succeeds. Repeat this request to resend after 60 seconds. Only the latest destination/code is valid. Code expires after five minutes and allows five failed attempts.
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body PhoneChangeRequest true "New mobile number"
// @Success 202 {object} shared.OTPResponse
// @Failure 400,401,409,429,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/phone-change [post]
func (c *JobSeekerController) RequestPhoneChange(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	var in PhoneChangeRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	if err := c.service.RequestPhoneChange(ctx.Request.Context(), seeker.ID, in.NewPhone); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusAccepted, shared.OTPResponse{Message: controllers.Translate(ctx, "successMessage.newPhoneOTP"), ExpiresIn: 300, ResendAfter: 60})
}

// VerifyPhoneChange godoc
// @Summary Verify the new phone and change your number
// @Description Requires the same logged-in account that requested the code. Consumes the OTP atomically. Login subsequently uses the new number; existing access tokens remain valid.
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body VerifyPhoneChangeRequest true "New mobile number and received code"
// @Success 200 {object} SignupResponse
// @Failure 400,401,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/phone-change/verify [post]
func (c *JobSeekerController) VerifyPhoneChange(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	var in VerifyPhoneChangeRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	result, err := c.service.VerifyPhoneChange(ctx.Request.Context(), seeker.ID, usecase.VerifySignupOTP{Phone: in.NewPhone, OTP: in.OTP})
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, SignupResponse{Data: IdentityFromJobSeeker(result)})
}

// DeleteAccount godoc
// @Summary Delete your job seeker account with password confirmation
// @Description Requires login and your current password. Permanently deletes the account and pending phone change, then removes its verification video. All existing tokens become unusable. Five failed password confirmations share the login throttle (15-minute window).
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body DeleteJobSeekerRequest true "Current password"
// @Success 200 {object} DeleteJobSeekerResponse
// @Failure 400,401,429,500 {object} controllers.ErrorResponse
// @Router /job-seekers/me [delete]
func (c *JobSeekerController) DeleteAccount(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	var in DeleteJobSeekerRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	if err := c.service.DeleteAccount(ctx.Request.Context(), seeker.ID, in.Password); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, DeleteJobSeekerResponse{Message: controllers.Translate(ctx, "successMessage.accountDeleted")})
}
