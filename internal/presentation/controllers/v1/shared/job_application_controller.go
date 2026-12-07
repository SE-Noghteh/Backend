package shared

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type JobApplicationController struct {
	service usecase.JobApplicationService
}

func NewJobApplicationController(service usecase.JobApplicationService) *JobApplicationController {
	return &JobApplicationController{service: service}
}

type submitJobApplicationRequest struct {
	Message string `json:"message" maxLength:"2000" example:"برای همکاری در این پروژه علاقه‌مندم."`
}

type decideJobApplicationRequest struct {
	Decision entities.JobApplicationDecision `json:"decision" binding:"required"`
}

// Submit godoc
// @Summary Submit an application for an opportunity
// @ID submitJobApplication
// @Description The authenticated job seeker can apply once per published work or internship opportunity while applications are open and age requirements are met. The message is optional.
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Opportunity ID" minimum(1)
// @Param request body submitJobApplicationRequest false "Optional application message"
// @Success 201 {object} entities.JobApplication
// @Failure 400,401,403,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/opportunities/{id}/applications [post]
func (c *JobApplicationController) Submit(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidOpportunityID")
		return
	}
	var request submitJobApplicationRequest
	if ctx.Request.Body != nil && ctx.Request.Body != http.NoBody {
		err := controllers.ReceiveJSON(ctx, &request, MaxJSONBodyBytes)
		if err != nil && !errors.Is(err, io.EOF) {
			controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
			return
		}
	}
	application, err := c.service.SubmitApplication(ctx.Request.Context(), seeker.ID, id, request.Message)
	respondJobApplication(ctx, http.StatusCreated, application, err)
}

// ListMine godoc
// @Summary List the signed-in job seeker's applications
// @ID listJobSeekerJobApplications
// @Description Returns the job seeker's applications newest first, with their current status and any linked agreement.
// @Tags Job seekers
// @Security BearerAuth
// @Produce json
// @Param job_posting_id query int false "Filter by posting ID" minimum(1)
// @Param status query string false "Filter by application status" Enums(pending,negotiating,rejected,closed,selected)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Number of results to skip" minimum(0) default(0)
// @Success 200 {object} entities.JobSeekerJobApplicationPage
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/applications [get]
func (c *JobApplicationController) ListMine(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	var filters entities.JobSeekerJobApplicationFilters
	if err := controllers.ReceiveQuery(ctx, &filters); err != nil || (ctx.Request.URL.Query().Has("job_posting_id") && filters.JobPostingID == 0) {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	page, err := c.service.ListJobSeekerApplications(ctx.Request.Context(), seeker.ID, filters)
	respondJobApplication(ctx, http.StatusOK, page, err)
}

// GetMine godoc
// @Summary Get one of the signed-in job seeker's applications
// @ID getJobSeekerJobApplication
// @Description Returns the current status of the application and any linked agreement. Use the application ID returned on submission.
// @Tags Job seekers
// @Security BearerAuth
// @Produce json
// @Param id path int true "Application ID" minimum(1)
// @Success 200 {object} entities.JobSeekerJobApplication
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/applications/{id} [get]
func (c *JobApplicationController) GetMine(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	application, err := c.service.GetJobSeekerApplication(ctx.Request.Context(), seeker.ID, id)
	respondJobApplication(ctx, http.StatusOK, application, err)
}

// ListOwned godoc
// @Summary List applications for the employer's postings
// @ID listEmployerJobApplications
// @Description Returns applications for the authenticated employer's postings. For each distinct requested skill, match_percent averages 100 for completed collaboration evidence, 60 for a profile skill, or 0 when absent. Posts without skills return null. best_match sorts by match percentage, then average employer rating on related completed collaborations, then newest application.
// @Tags Job applications
// @Security BearerAuth
// @Produce json
// @Param job_posting_id query int false "Filter by posting ID" minimum(1)
// @Param status query string false "Filter by application status" Enums(pending,negotiating,rejected,closed,selected)
// @Param sort query string false "Sort applicants" Enums(newest,best_match)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Number of results to skip" minimum(0) default(0)
// @Success 200 {object} entities.JobApplicationPage
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /employer/applications [get]
func (c *JobApplicationController) ListOwned(ctx *gin.Context) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	var filters entities.JobApplicationFilters
	if err := controllers.ReceiveQuery(ctx, &filters); err != nil || (ctx.Request.URL.Query().Has("job_posting_id") && filters.JobPostingID == 0) {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	page, err := c.service.ListApplications(ctx.Request.Context(), token, filters)
	respondJobApplication(ctx, http.StatusOK, page, err)
}

// Decide godoc
// @Summary Approve or reject a job application
// @ID decideJobApplication
// @Description Only the posting owner can decide a pending application. Approving an applicant reserves the posting and returns the pending agreement ID. A posting can have only one active agreement. Reject moves it to rejected. Repeating the same decision returns the saved state.
// @Tags Job applications
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Application ID" minimum(1)
// @Param request body decideJobApplicationRequest true "Approve or reject the application"
// @Success 200 {object} entities.JobApplication
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/applications/{id}/decision [put]
func (c *JobApplicationController) Decide(ctx *gin.Context) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	var request decideJobApplicationRequest
	if err := controllers.ReceiveJSON(ctx, &request, MaxJSONBodyBytes); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	application, err := c.service.DecideApplication(ctx.Request.Context(), token, id, request.Decision)
	respondJobApplication(ctx, http.StatusOK, application, err)
}

func respondJobApplication(ctx *gin.Context, status int, body any, err error) {
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, status, body)
}
