package shared

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
)

func (c *WorkAgreementController) mutateWork(ctx *gin.Context, action entities.WorkAction, read func(*entities.WorkActionInput) any) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	var input entities.WorkActionInput
	if read != nil {
		body := read(&input)
		limit := int64(MaxJSONBodyBytes)
		if action == entities.SubmitWorkPlan || action == entities.ReviewWorkPlan {
			limit = 1024 * 1024
		}
		if !receiveWorkJSON(ctx, body, limit) {
			return
		}
	}
	input.IdempotencyKey = ctx.GetHeader("Idempotency-Key")
	agreement, err := c.service.ApplyWorkAction(ctx.Request.Context(), token, id, action, input)
	respondJobApplication(ctx, http.StatusOK, agreement, err)
}

func receiveWorkJSON(ctx *gin.Context, body any, maxBytes int64) bool {
	decoder := controllers.StrictJSONDecoder(ctx, maxBytes)
	if err := decoder.Decode(body); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidJSON")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidJSON")
		return false
	}
	if err := binding.Validator.ValidateStruct(body); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return false
	}
	return true
}

// @Summary Submit main work terms for the job seeker
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkTerms true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/terms [put]
func (c *WorkAgreementController) SubmitWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.SubmitWorkTerms, func(input *entities.WorkActionInput) any { return &input.Terms })
}

// @Summary Approve the employer’s work terms as the selected job seeker
// @Tags Work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/terms/approval [put]
func (c *WorkAgreementController) ApproveWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ApproveWorkTerms, nil)
}

// @Summary Withdraw the work agreement before the job seeker approves the terms
// @Tags Work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/terms/cancellation [put]
func (c *WorkAgreementController) CancelWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.CancelWorkTerms, nil)
}

// @Summary Submit an ordered delivery plan as the employer
// @Description Send the last reviewed base_revision (zero for the first plan). Versions must use chronological dates and payment percentages totaling 100.
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkPlanInput true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/delivery-plan [put]
func (c *WorkAgreementController) SubmitWorkPlan(ctx *gin.Context) {
	c.mutateWork(ctx, entities.SubmitWorkPlan, func(input *entities.WorkActionInput) any { return &input.Plan })
}

// @Summary Approve the plan or request changes as the job seeker
// @Description Send one comment per version requiring changes, keyed by its one-based position in the reviewed revision.
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkPlanReview true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/delivery-plan/review [put]
func (c *WorkAgreementController) ReviewWorkPlan(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ReviewWorkPlan, func(input *entities.WorkActionInput) any { return &input.PlanReview })
}

// @Summary Accept the final agreement for the approved plan revision
// @Description Both parties must accept the same revision. Funding from the employer wallet is attempted after all required approvals. An employer can retry this request if funds become available separately.
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkFinalApproval true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/final-approval [put]
func (c *WorkAgreementController) ApproveWorkFinal(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ApproveWorkFinal, func(input *entities.WorkActionInput) any { return &input.FinalApproval })
}

// @Summary Approve or decline the final agreement for a linked child
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkParentDecision true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/parent-decision [put]
func (c *WorkAgreementController) DecideWorkParent(ctx *gin.Context) {
	c.mutateWork(ctx, entities.DecideWorkParent, func(input *entities.WorkActionInput) any { return &input.ParentDecision })
}

// @Summary Add test credit to the employer wallet for an agreement awaiting funds
// @Description Credits the requested amount while the wallet is short and attempts to reserve the full agreed amount. The same key and amount can be retried safely.
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkTopUpInput true "Request"
// @Param Idempotency-Key header string true "Stable top-up attempt key" maxlength(128)
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/wallet/top-up [post]
func (c *WorkAgreementController) TopUpWorkWallet(ctx *gin.Context) {
	c.mutateWork(ctx, entities.TopUpWorkWallet, func(input *entities.WorkActionInput) any { return &input.TopUp })
}

// @Summary Rate a completed work collaboration once per party
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkRatingInput true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/ratings [post]
func (c *WorkAgreementController) RateWork(ctx *gin.Context) {
	c.mutateWork(ctx, entities.RateWork, func(input *entities.WorkActionInput) any { return &input.Rating })
}

func workSubmissionAccess(ctx *gin.Context) (string, uint64, int, int, bool) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return "", 0, 0, 0, false
	}
	version, ok := workflowTarget(ctx, "version")
	if !ok {
		return "", 0, 0, 0, false
	}
	attempt, ok := workflowTarget(ctx, "attempt")
	if !ok {
		return "", 0, 0, 0, false
	}
	ctx.Header("Cache-Control", "no-store")
	return token, id, int(version), int(attempt), true
}

// @Summary Upload evidence for the current work version and attempt
// @Description Use the current_version and next_attempt from the contract detail. Repeat attachments for multiple files.
// @Tags Work agreements
// @Security BearerAuth
// @Accept mpfd
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachments formData file true "Evidence files (PDF, PNG or JPEG)"
// @Success 201 {object} entities.WorkAgreement
// @Failure 400,401,404,409,413,500,503 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/versions/{version}/submissions/{attempt} [put]
func (c *WorkAgreementController) SubmitWorkVersion(ctx *gin.Context) {
	token, id, version, attempt, ok := workSubmissionAccess(ctx)
	if !ok || !ReceiveMultipart(ctx, usecase.MaxJobPostingAttachments*usecase.MaxJobPostingAttachmentBytes+128*1024) {
		return
	}
	form := ctx.Request.MultipartForm
	defer form.RemoveAll()
	headers := form.File["attachments"]
	if len(form.Value) != 0 || len(form.File) != 1 || len(headers) == 0 || len(headers) > usecase.MaxJobPostingAttachments {
		controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
		return
	}
	var opened MultipartFiles
	defer opened.Close()
	files := make([]ports.UploadFile, 0, len(headers))
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
			return
		}
		opened.closers = append(opened.closers, file)
		files = append(files, ports.UploadFile{Name: header.Filename, Body: file})
	}
	agreement, err := c.service.SubmitWorkVersion(ctx.Request.Context(), token, id, version, attempt, files)
	respondJobApplication(ctx, http.StatusCreated, agreement, err)
}

// @Summary Approve the current submission or request a correction as the employer
// @Description Approval releases the agreed share and unlocks the next version. A correction requires a comment and opens another attempt for the same version.
// @Tags Work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param input body entities.WorkSubmissionReview true "Submission decision"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/versions/{version}/submissions/{attempt}/review [put]
func (c *WorkAgreementController) ReviewWorkVersion(ctx *gin.Context) {
	token, id, version, attempt, ok := workSubmissionAccess(ctx)
	if !ok {
		return
	}
	input := entities.WorkActionInput{Version: version, Attempt: attempt}
	if !receiveWorkJSON(ctx, &input.SubmissionReview, MaxJSONBodyBytes) {
		return
	}
	agreement, err := c.service.ApplyWorkAction(ctx.Request.Context(), token, id, entities.ReviewWorkVersion, input)
	respondJobApplication(ctx, http.StatusOK, agreement, err)
}

// @Summary Get a private download URL for work evidence
// @Tags Work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachmentId path int true "Attachment ID" minimum(1)
// @Success 200 {object} DocumentURLResponse
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId} [get]
func (c *WorkAgreementController) WorkAttachmentURL(ctx *gin.Context) {
	token, id, version, attempt, ok := workSubmissionAccess(ctx)
	if !ok {
		return
	}
	attachment, ok := workflowTarget(ctx, "attachmentId")
	if !ok {
		return
	}
	url, err := c.service.WorkSubmissionAttachmentURL(ctx.Request.Context(), token, id, version, attempt, attachment)
	respondJobApplication(ctx, http.StatusOK, DocumentURLResponse{URL: url, ExpiresIn: 300}, err)
}

// @Summary Read work ratings as a participant or an administrator
// @Tags Work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementRating
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /work-agreements/{id}/ratings [get]
func (c *WorkAgreementController) WorkRatings(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	agreement, err := c.service.Read(ctx.Request.Context(), token, id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	if agreement.Work == nil || agreement.Work.Ratings == nil {
		controllers.RespondError(ctx, domainerrors.ErrAgreementNotFound)
		return
	}
	respondJobApplication(ctx, http.StatusOK, agreement.Work.Ratings, nil)
}
