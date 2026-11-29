package shared

import (
	"context"
	"encoding/json"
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
// @Description Supply X-Signup-Tracking-Code from verify-otp, or authenticate with the account's bearer token. The tracking code stays valid after cancellation.
// @Tags Signup review
// @Produce json
// @Param X-Signup-Tracking-Code header string false "Signup tracking code"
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

// Resubmit godoc
// @Summary Correct the signup form and return it to admin review
// @Description Only available in needs_correction. Send the current correction_attempts and changed fields. Omitted fields and files retain their saved values. Document parts must match the role's signup file names.
// @Tags Signup review
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param correction_attempts formData int true "Current number of submitted corrections"
// @Param data formData string false "JSON object with changed fields"
// @Param identity_document formData file false "Replacement identity document"
// @Param verification_video formData file false "Replacement verification video for job seekers and employers"
// @Param consent_video formData file false "Replacement consent video for parents"
// @Param business_license formData file false "Replacement business license for individual employers"
// @Param establishment_document formData file false "Replacement establishment document for legal employers"
// @Param activity_license formData file false "Replacement activity license for legal employers"
// @Param authorization_document formData file false "Replacement authorization document for legal employers"
// @Success 200 {object} valueobjects.SignupReviewStatus
// @Failure 400,401,409,413,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/signup [put]
// @Router /parents/signup [put]
// @Router /individual-employers/signup [put]
// @Router /legal-employers/signup [put]
func (c *SignupReviewController) Resubmit(role enums.AccountRole, maxBytes int64) gin.HandlerFunc {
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
		in := usecase.SignupCorrection{ExpectedAttempt: attempt, Files: make(map[string]*ports.UploadFile)}
		for field, values := range form.Value {
			switch field {
			case "correction_attempts":
			case "data":
				if len(values) != 1 || len(values[0]) > 64*1024 || json.Unmarshal([]byte(values[0]), &in.Data) != nil || in.Data == nil {
					controllers.RespondError(ctx, domainerrors.ErrInvalidSignup)
					return
				}
			default:
				controllers.RespondError(ctx, domainerrors.ErrInvalidSignup)
				return
			}
		}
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
