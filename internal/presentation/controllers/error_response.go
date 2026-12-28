package controllers

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/bootstrap"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/exceptions"
)

var domainErrorResponses = []struct {
	err    error
	status int
	key    string
}{
	{domainerrors.ErrInvalidAdminCredentials, http.StatusUnauthorized, "errors.invalidAdminCredentials"},
	{domainerrors.ErrInvalidCredentials, http.StatusUnauthorized, "errors.invalidCredentials"},
	{domainerrors.ErrUnauthenticated, http.StatusUnauthorized, "errors.unauthenticated"},
	{domainerrors.ErrInvalidReview, http.StatusBadRequest, "errors.invalidReview"},
	{domainerrors.ErrReviewNotFound, http.StatusNotFound, "errors.accountNotFound"},
	{domainerrors.ErrReviewDocumentNotFound, http.StatusNotFound, "errors.reviewDocumentNotFound"},
	{domainerrors.ErrSignupReviewConflict, http.StatusConflict, "errors.signupReviewConflict"},
	{domainerrors.ErrSignupIncomplete, http.StatusConflict, "errors.signupIncomplete"},
	{domainerrors.ErrParentRequestNotFound, http.StatusNotFound, "errors.parentRequestNotFound"},
	{domainerrors.ErrInvalidParent, http.StatusBadRequest, "errors.invalidParent"},
	{domainerrors.ErrInvalidInvitation, http.StatusBadRequest, "errors.invalidInvitation"},
	{domainerrors.ErrParentRequired, http.StatusBadRequest, "errors.parentRequired"},
	{domainerrors.ErrParentAlreadyRegistered, http.StatusConflict, "errors.parentAlreadyRegistered"},
	{domainerrors.ErrParentNotRegistered, http.StatusBadRequest, "errors.parentNotRegistered"},
	{domainerrors.ErrParentAlreadyConnected, http.StatusConflict, "errors.parentAlreadyConnected"},
	{domainerrors.ErrInvalidSignup, http.StatusBadRequest, "errors.invalidSignup"},
	{domainerrors.ErrInvalidUpload, http.StatusBadRequest, "errors.invalidUpload"},
	{domainerrors.ErrStorageUnavailable, http.StatusServiceUnavailable, "errors.storageUnavailable"},
	{domainerrors.ErrNoPendingSignup, http.StatusBadRequest, "errors.noPendingSignup"},
	{domainerrors.ErrLoginThrottled, http.StatusTooManyRequests, "errors.loginThrottled"},
	{domainerrors.ErrInvalidOTP, http.StatusUnauthorized, "errors.invalidOTP"},
	{domainerrors.ErrInvalidResetToken, http.StatusUnauthorized, "errors.invalidResetToken"},
	{domainerrors.ErrSignupConflict, http.StatusConflict, "errors.signupConflict"},
	{domainerrors.ErrOTPTooSoon, http.StatusTooManyRequests, "errors.otpTooSoon"},
	{domainerrors.ErrSMSUnavailable, http.StatusServiceUnavailable, "errors.smsUnavailable"},
	{domainerrors.ErrEmployerNotApproved, http.StatusForbidden, "errors.employerNotApproved"},
	{domainerrors.ErrInvalidJobPosting, http.StatusBadRequest, "errors.invalidJobPosting"},
	{domainerrors.ErrJobPostingNotFound, http.StatusNotFound, "errors.jobPostingNotFound"},
	{domainerrors.ErrInvalidFinanceInput, http.StatusBadRequest, "errors.invalidFinanceInput"},
	{domainerrors.ErrFinanceNotFound, http.StatusNotFound, "errors.financeNotFound"},
	{domainerrors.ErrFinanceAccountNotEmpty, http.StatusConflict, "errors.financeAccountNotEmpty"},
	{domainerrors.ErrFinanceConflict, http.StatusConflict, "errors.financeConflict"},
	{domainerrors.ErrFinanceIdentityRequired, http.StatusForbidden, "errors.financeIdentityRequired"},
	{domainerrors.ErrFinanceDestinationUnverified, http.StatusForbidden, "errors.financeDestinationUnverified"},
	{domainerrors.ErrEmployerWalletNotEmpty, http.StatusConflict, "errors.employerWalletNotEmpty"},
	{domainerrors.ErrInsufficientWalletBalance, http.StatusPaymentRequired, "errors.insufficientWalletBalance"},
	{domainerrors.ErrInvalidPublicationKey, http.StatusBadRequest, "errors.invalidPublicationKey"},
	{domainerrors.ErrPublicationKeyConflict, http.StatusConflict, "errors.publicationKeyConflict"},
	{domainerrors.ErrJobPostingNotPublishable, http.StatusConflict, "errors.jobPostingNotPublishable"},
	{domainerrors.ErrInvalidTicket, http.StatusBadRequest, "errors.invalidTicket"},
	{domainerrors.ErrTicketReference, http.StatusBadRequest, "errors.ticketReference"},
	{domainerrors.ErrTicketNotFound, http.StatusNotFound, "errors.ticketNotFound"},
	{domainerrors.ErrTicketClosed, http.StatusConflict, "errors.ticketClosed"},
	{domainerrors.ErrInvalidJobApplication, http.StatusBadRequest, "errors.invalidJobApplication"},
	{domainerrors.ErrJobApplicationAgeIneligible, http.StatusForbidden, "errors.jobApplicationAgeIneligible"},
	{domainerrors.ErrJobApplicationsClosed, http.StatusConflict, "errors.jobApplicationsClosed"},
	{domainerrors.ErrJobApplicationAlreadyExists, http.StatusConflict, "errors.jobApplicationAlreadyExists"},
	{domainerrors.ErrJobApplicationNotFound, http.StatusNotFound, "errors.jobApplicationNotFound"},
	{domainerrors.ErrInvalidPassport, http.StatusBadRequest, "errors.invalidPassport"},
	{domainerrors.ErrPortfolioNotFound, http.StatusNotFound, "errors.portfolioNotFound"},
	{domainerrors.ErrPortfolioProjectExists, http.StatusConflict, "errors.portfolioProjectExists"},
	{domainerrors.ErrAgreementNotFound, http.StatusNotFound, "errors.agreementNotFound"},
	{domainerrors.ErrInternshipCapacity, http.StatusConflict, "errors.internshipCapacity"},
	{domainerrors.ErrAgreementConflict, http.StatusConflict, "errors.agreementConflict"},
	{domainerrors.ErrAgreementStartDate, http.StatusConflict, "errors.agreementStartDate"},
	{domainerrors.ErrWorkPaymentUnavailable, http.StatusServiceUnavailable, "errors.workPaymentUnavailable"},
	{domainerrors.ErrJobApplicationDecided, http.StatusConflict, "errors.jobApplicationDecided"},
	{domainerrors.ErrInvalidJobSeekerSkills, http.StatusBadRequest, "errors.invalidSkills"},
	{domainerrors.ErrInvalidOpportunityFilters, http.StatusBadRequest, "errors.invalidOpportunityFilters"},
}

func RespondError(ctx *gin.Context, err error) {
	ctx.Abort()
	if ctx.Writer.Written() {
		return
	}

	tags := bootstrap.Run().Constants.ErrorTags
	var posting *domainerrors.JobPostingValidationError
	var binding *exceptions.BindingError
	var validation *exceptions.ValidationErrors
	var internship *exceptions.InternshipFieldError
	var field *exceptions.FieldError
	var conflict *exceptions.ConflictErrors
	var auth *exceptions.AuthError
	var forbidden *exceptions.ForbiddenError
	var missing *exceptions.NotFoundError
	var rateLimit *exceptions.RateLimitError

	switch {
	case errors.As(err, &posting) && posting != nil:
		respondFieldErrors(ctx, http.StatusBadRequest, posting.FieldErrors)
	case errors.As(err, &binding) && binding != nil:
		RespondErrorMessage(ctx, http.StatusBadRequest, tags.Binding)
	case errors.As(err, &validation) && validation != nil:
		respondFieldErrors(ctx, http.StatusUnprocessableEntity, validation.FieldErrors)
	case errors.As(err, &internship) && internship != nil:
		Respond(ctx, http.StatusUnprocessableEntity, Message{Text: "errors.invalidJobPosting"}, internship)
	case errors.As(err, &field) && field != nil:
		respondFieldErrors(ctx, http.StatusBadRequest, []exceptions.FieldError{*field})
	case errors.As(err, &conflict) && conflict != nil:
		respondFieldErrors(ctx, http.StatusConflict, conflict.Errors)
	case errors.As(err, &auth) && auth != nil:
		ctx.Header("WWW-Authenticate", "Bearer")
		RespondErrorMessage(ctx, http.StatusUnauthorized, auth.Type)
	case errors.As(err, &forbidden) && forbidden != nil:
		RespondErrorMessage(ctx, http.StatusForbidden, forbidden.Message, forbidden.Resource)
	case errors.As(err, &missing) && missing != nil:
		RespondErrorMessage(ctx, http.StatusNotFound, tags.NotFound, missing.Item)
	case errors.As(err, &rateLimit) && rateLimit != nil:
		RespondErrorMessage(ctx, http.StatusTooManyRequests, rateLimit.Type)
	default:
		respondDomainError(ctx, err)
	}
}

func RespondErrorMessage(ctx *gin.Context, status int, key string, params ...string) {
	ctx.Abort()
	if !ctx.Writer.Written() {
		Respond(ctx, status, Message{Text: key, Params: params}, nil)
	}
}

func respondFieldErrors(ctx *gin.Context, status int, fieldErrors []exceptions.FieldError) {
	messages := make([]Message, 0, len(fieldErrors))
	for _, fieldError := range fieldErrors {
		tag := "errors." + strings.TrimPrefix(fieldError.Tag, "errors.")
		messages = append(messages, Message{Text: tag, Params: []string{fieldError.Field}})
	}
	Respond(ctx, status, messages, nil)
}

func respondDomainError(ctx *gin.Context, err error) {
	for _, response := range domainErrorResponses {
		if !errors.Is(err, response.err) {
			continue
		}
		switch response.err {
		case domainerrors.ErrInvalidCredentials, domainerrors.ErrUnauthenticated:
			ctx.Header("WWW-Authenticate", "Bearer")
		case domainerrors.ErrLoginThrottled:
			ctx.Header("Retry-After", "900")
		case domainerrors.ErrOTPTooSoon:
			ctx.Header("Retry-After", "60")
		}
		RespondErrorMessage(ctx, response.status, response.key)
		return
	}
	slog.Error("unhandled HTTP error", "type", fmt.Sprintf("%T", err), "route", ctx.FullPath())
	RespondErrorMessage(ctx, http.StatusInternalServerError, bootstrap.Run().Constants.ErrorTags.Generic)
}
