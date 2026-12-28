package employer

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
)

type workPostingDraftResponse struct {
	ID     uint64 `json:"id"`
	Status string `json:"status" enums:"draft"`
}

type workPostingReviewResponse struct {
	ID          uint64                                 `json:"id"`
	Status      string                                 `json:"status"`
	Title       string                                 `json:"title"`
	Description string                                 `json:"description"`
	Details     workPostingReviewDetails               `json:"details"`
	Attachments []usecase.JobPostingAttachmentDownload `json:"attachments"`
}

type workPostingReviewDetails struct {
	workPostingDetails
	Versions []entities.WorkVersionInput `json:"versions,omitempty"`
}

func newWorkPostingReviewResponse(posting *usecase.JobPostingReview, details entities.JobPostingDetails) workPostingReviewResponse {
	return workPostingReviewResponse{
		ID: posting.ID, Status: posting.Status, Title: posting.Title, Description: posting.Description,
		Attachments: posting.Attachments,
		Details: workPostingReviewDetails{
			workPostingDetails: workPostingDetails{
				Category: details.Category, Skills: details.Skills, ExpectedOutput: details.ExpectedOutput,
				DeliveryFormat: details.DeliveryFormat, ApplyDeadline: details.ApplyDeadline, StartDate: details.StartDate,
				DeliveryDeadline: details.DeliveryDeadline, BudgetToman: details.BudgetToman, ReleaseMode: details.ReleaseMode.OrDefault(),
				MinimumAge: details.MinimumAge, MaximumAge: details.MaximumAge,
			},
			Versions: details.Versions,
		},
	}
}

// @Summary Save a work posting draft with its delivery plan
// @Description Save the completed form before the frontend review step. With an HTTP client, multipart/form-data accepts JSON in the posting field and files in repeated attachments fields.
// @Description Invalid fields return HTTP 400 with a messages map keyed by JSON field path, such as details.start_date or details.versions[0].delivery_date.
// @Tags Work postings
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body saveWorkPostingRequest true "Work posting draft"
// @Success 201 {object} workPostingDraftResponse
// @Failure 400,401,403,413,500,503 {object} controllers.ErrorResponse
// @Router /employer/job-postings/drafts [post]
func (c *EmployerJobPostingController) CreateWorkDraft(ctx *gin.Context) {
	token, ok := jobPostingToken(ctx)
	if !ok {
		return
	}
	if ctx.ContentType() == "multipart/form-data" {
		c.receiveWorkPostingWithAttachments(ctx, token)
		return
	}
	input, err := bindJobPosting(ctx, entities.WorkPosting)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	c.saveWorkDraft(ctx, token, input, nil)
}

func (c *EmployerJobPostingController) saveWorkDraft(ctx *gin.Context, token string, input usecase.SaveJobPosting, files []ports.UploadFile) {
	posting, err := c.service.CreateWorkDraft(ctx.Request.Context(), token, input, files)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusCreated, workPostingDraftResponse{ID: posting.ID, Status: posting.Status})
}

// @Summary Pay the publication fee and publish the saved work draft
// @Description Atomically charges the publication fee and publishes the saved draft. Repeating the request for the same posting returns its receipt.
// @Tags Work postings
// @Security BearerAuth
// @Produce json
// @Param id path int true "Draft posting ID" minimum(1)
// @Success 200 {object} entities.JobPostingPublication
// @Failure 400,401,402,403,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/job-postings/{id}/publish [post]
func (c *EmployerJobPostingController) PublishWorkDraft(ctx *gin.Context) {
	token, id, ok := jobPostingAccess(ctx)
	if !ok {
		return
	}
	receipt, err := c.service.PublishWorkDraft(ctx.Request.Context(), token, id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, receipt)
}
