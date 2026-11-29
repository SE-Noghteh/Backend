package jobseeker

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type JobSeekerAuthController struct{ service usecase.JobSeekerAuthService }

func NewJobSeekerAuthController(service usecase.JobSeekerAuthService) *JobSeekerAuthController {
	return &JobSeekerAuthController{service: service}
}

// Login godoc
// @Summary Login with phone and password
// @Description Requires a verified account. Returns an expiring JWT. Swagger automatically authorizes subsequent requests after successful login. Other clients must send Authorization: Bearer <access_token>. Five failed attempts per phone within 15 minutes block further login attempts until the window ends.
// @Tags Job seekers
// @Accept json
// @Produce json
// @Param request body shared.LoginRequest true "Phone and password"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 429 {object} controllers.ErrorResponse
// @Failure 500 {object} controllers.ErrorResponse
// @Router /job-seekers/login [post]
func (c *JobSeekerAuthController) Login(ctx *gin.Context) {
	var in shared.LoginRequest
	if !shared.ReceiveJSON(ctx, &in) {
		return
	}
	result, err := c.service.Login(ctx.Request.Context(), in.Input())
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Pragma", "no-cache")
	controllers.RespondJSON(ctx, http.StatusOK, LoginResponse{AccessTokenResponse: shared.AccessTokenResponse{AccessToken: result.AccessToken.Value, TokenType: "Bearer", ExpiresAt: result.AccessToken.ExpiresAt}, Data: IdentityFromJobSeeker(result.JobSeeker)})
}

// Me godoc
// @Summary Get the logged-in job seeker
// @Description Returns the identity of the verified account identified by the JWT.
// @Tags Job seekers
// @Produce json
// @Security BearerAuth
// @Success 200 {object} SignupResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 500 {object} controllers.ErrorResponse
// @Router /job-seekers/me [get]
func (c *JobSeekerAuthController) Me(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, SignupResponse{Data: IdentityFromJobSeeker(seeker)})
}

// Logout godoc
// @Summary Logout the current access token
// @Description Permanently revokes this token until its expiration. Other login sessions stay active. Repeating logout with the same unexpired token returns 204. Swagger clears its authorization after successful logout.
// @Tags Job seekers
// @Security BearerAuth
// @Success 204 "Logged out"
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 500 {object} controllers.ErrorResponse
// @Router /job-seekers/logout [post]
func (c *JobSeekerAuthController) Logout(ctx *gin.Context) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		ctx.Header("WWW-Authenticate", "Bearer")
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.bearerRequired")
		return
	}
	if err := c.service.Logout(ctx.Request.Context(), token); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondNoContent(ctx)
}
