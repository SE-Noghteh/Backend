package shared

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
)

const workRoleKey = "workAgreementRole"

func WorkAgreementRole(role enums.AccountRole) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Set(workRoleKey, role)
	}
}

func workAgreementRole(ctx *gin.Context) enums.AccountRole {
	role, _ := ctx.Get(workRoleKey)
	accountRole, _ := role.(enums.AccountRole)
	return accountRole
}

func (c *WorkAgreementController) readWork(ctx *gin.Context, collaboration bool) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	agreement, err := c.service.ReadWork(ctx.Request.Context(), token, workAgreementRole(ctx), id)
	if collaboration {
		respondWorkCollaboration(ctx, http.StatusOK, agreement, err)
		return
	}
	respondWorkAgreement(ctx, http.StatusOK, agreement, err)
}

func (c *WorkAgreementController) listWork(ctx *gin.Context, scope entities.AgreementListScope) {
	ctx.Header("Cache-Control", "no-store")
	c.list(ctx, workAgreementRole(ctx), scope)
}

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
	agreement, err := c.service.ApplyWorkAction(ctx.Request.Context(), token, workAgreementRole(ctx), id, action, input)
	switch action {
	case entities.TopUpWorkWallet, entities.RateWork:
		respondWorkCollaboration(ctx, http.StatusOK, agreement, err)
	default:
		respondWorkAgreement(ctx, http.StatusOK, agreement, err)
	}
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
// @Tags Employer work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkTerms true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/terms [put]
func (c *WorkAgreementController) SubmitWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.SubmitWorkTerms, func(input *entities.WorkActionInput) any { return &input.Terms })
}

// @Summary Approve the employer’s work terms as the selected job seeker
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id}/terms/approval [put]
func (c *WorkAgreementController) ApproveWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ApproveWorkTerms, nil)
}

// @Summary Withdraw the work agreement before the job seeker approves the terms
// @Tags Employer work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/terms/cancellation [put]
func (c *WorkAgreementController) CancelWorkTerms(ctx *gin.Context) {
	c.mutateWork(ctx, entities.CancelWorkTerms, nil)
}

// @Summary Submit an ordered delivery plan as the employer
// @Description This endpoint serves older agreements. Edit the work posting to revise a plan supplied by the posting. For an older agreement, send the last reviewed base_revision and versions with chronological dates and payment percentages totaling 100.
// @Tags Employer work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkPlanInput true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/delivery-plan [put]
func (c *WorkAgreementController) SubmitWorkPlan(ctx *gin.Context) {
	c.mutateWork(ctx, entities.SubmitWorkPlan, func(input *entities.WorkActionInput) any { return &input.Plan })
}

// @Summary Approve the plan or request changes as the job seeker
// @Description Send one comment per version requiring changes, keyed by its one-based position in the reviewed revision.
// @Description For a plan supplied by the posting, send version with decision approve to approve one version. Omit version to approve the full revision. Posting edits create a new revision and clear partial approvals.
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkPlanReview true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id}/delivery-plan/review [put]
func (c *WorkAgreementController) ReviewWorkPlan(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ReviewWorkPlan, func(input *entities.WorkActionInput) any { return &input.PlanReview })
}

// @Summary Accept the final agreement for the approved plan revision
// @Description Both parties must accept the same revision. After all required approvals, the response includes collaboration_path and funding from the employer wallet is attempted.
// @Tags Employer work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkFinalApproval true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/final-approval [put]
func (c *WorkAgreementController) EmployerWorkFinal(ctx *gin.Context) {
	c.approveWorkFinal(ctx)
}

// @Summary Accept the final agreement for the approved plan revision
// @Description Both parties must accept the same revision. After all required approvals, the response includes collaboration_path and funding from the employer wallet is attempted.
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkFinalApproval true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id}/final-approval [put]
func (c *WorkAgreementController) SeekerWorkFinal(ctx *gin.Context) {
	c.approveWorkFinal(ctx)
}

func (c *WorkAgreementController) approveWorkFinal(ctx *gin.Context) {
	c.mutateWork(ctx, entities.ApproveWorkFinal, func(input *entities.WorkActionInput) any { return &input.FinalApproval })
}

// @Summary Approve or decline the final agreement for a linked child
// @Tags Parent work agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkParentDecision true "Request"
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /parents/work-agreements/{id}/parent-decision [put]
func (c *WorkAgreementController) DecideWorkParent(ctx *gin.Context) {
	c.mutateWork(ctx, entities.DecideWorkParent, func(input *entities.WorkActionInput) any { return &input.ParentDecision })
}

// @Summary Add test credit to the employer wallet for an agreement awaiting funds
// @Description Credits the requested amount while the wallet is short and attempts to reserve the full agreed price. Send amount_toman of 0 to retry with the existing balance. Reuse the same key and amount when retrying.
// @Tags Employer work collaborations
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkTopUpInput true "Request"
// @Param Idempotency-Key header string true "Stable top-up attempt key" maxlength(128)
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id}/wallet/top-up [post]
func (c *WorkAgreementController) TopUpWorkWallet(ctx *gin.Context) {
	c.mutateWork(ctx, entities.TopUpWorkWallet, func(input *entities.WorkActionInput) any { return &input.TopUp })
}

// @Summary Rate a completed work collaboration once per party
// @Tags Employer work collaborations
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkRatingInput true "Request"
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id}/ratings [post]
func (c *WorkAgreementController) EmployerWorkRate(ctx *gin.Context) {
	c.rateWork(ctx)
}

// @Summary Rate a completed work collaboration once per party
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param input body entities.WorkRatingInput true "Request"
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations/{id}/ratings [post]
func (c *WorkAgreementController) SeekerWorkRate(ctx *gin.Context) {
	c.rateWork(ctx)
}

func (c *WorkAgreementController) rateWork(ctx *gin.Context) {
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
// @Description Use the submit_version action path returned by the contract detail. Repeat attachments for multiple files.
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Accept mpfd
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachments formData file true "Evidence files (PDF, PNG or JPEG)"
// @Success 201 {object} WorkCollaborationResponse
// @Failure 400,401,404,409,413,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations/{id}/versions/{version}/submissions/{attempt} [put]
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
	respondWorkCollaboration(ctx, http.StatusCreated, agreement, err)
}

// @Summary Approve the current submission or request a correction as the employer
// @Description Approval releases the agreed share and unlocks the next version. A correction requires a comment and opens another attempt for the same version.
// @Tags Employer work collaborations
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param input body entities.WorkSubmissionReview true "Submission decision"
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id}/versions/{version}/submissions/{attempt}/review [put]
func (c *WorkAgreementController) ReviewWorkVersion(ctx *gin.Context) {
	token, id, version, attempt, ok := workSubmissionAccess(ctx)
	if !ok {
		return
	}
	input := entities.WorkActionInput{Version: version, Attempt: attempt}
	if !receiveWorkJSON(ctx, &input.SubmissionReview, MaxJSONBodyBytes) {
		return
	}
	agreement, err := c.service.ApplyWorkAction(ctx.Request.Context(), token, workAgreementRole(ctx), id, entities.ReviewWorkVersion, input)
	respondWorkCollaboration(ctx, http.StatusOK, agreement, err)
}

// @Summary Get a private download URL for work evidence
// @Description Use the download_path from the submission attachment. Attachment IDs start at 1 within each submission attempt.
// @Tags Employer work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachmentId path int true "Attachment ID from the selected submission attempt" minimum(1)
// @Success 200 {object} DocumentURLResponse
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId} [get]
func (c *WorkAgreementController) EmployerWorkAttachment(ctx *gin.Context) {
	c.workAttachmentURL(ctx)
}

// @Summary Get a private download URL for work evidence
// @Description Use the download_path from the submission attachment. Attachment IDs start at 1 within each submission attempt.
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachmentId path int true "Attachment ID from the selected submission attempt" minimum(1)
// @Success 200 {object} DocumentURLResponse
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations/{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId} [get]
func (c *WorkAgreementController) SeekerWorkAttachment(ctx *gin.Context) {
	c.workAttachmentURL(ctx)
}

// @Summary Get a private download URL for work evidence
// @Description Use the download_path from the submission attachment. Attachment IDs start at 1 within each submission attempt.
// @Tags Admin work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param version path int true "Version number" minimum(1)
// @Param attempt path int true "Submission attempt" minimum(1)
// @Param attachmentId path int true "Attachment ID from the selected submission attempt" minimum(1)
// @Success 200 {object} DocumentURLResponse
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /admin/work-collaborations/{id}/versions/{version}/submissions/{attempt}/attachments/{attachmentId} [get]
func (c *WorkAgreementController) AdminWorkAttachment(ctx *gin.Context) {
	c.workAttachmentURL(ctx)
}

func (c *WorkAgreementController) workAttachmentURL(ctx *gin.Context) {
	token, id, version, attempt, ok := workSubmissionAccess(ctx)
	if !ok {
		return
	}
	attachment, ok := workflowTarget(ctx, "attachmentId")
	if !ok {
		return
	}
	url, err := c.service.WorkSubmissionAttachmentURL(ctx.Request.Context(), token, workAgreementRole(ctx), id, version, attempt, attachment)
	respondJobApplication(ctx, http.StatusOK, DocumentURLResponse{URL: url, ExpiresIn: 300}, err)
}

// @Summary Read work ratings as a participant or an administrator
// @Tags Employer work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} WorkRatingResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id}/ratings [get]
func (c *WorkAgreementController) EmployerWorkRatings(ctx *gin.Context) {
	c.workRatings(ctx)
}

// @Summary Read work ratings as a participant or an administrator
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} WorkRatingResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations/{id}/ratings [get]
func (c *WorkAgreementController) SeekerWorkRatings(ctx *gin.Context) {
	c.workRatings(ctx)
}

// @Summary Read work ratings as a participant or an administrator
// @Tags Admin work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} WorkRatingResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /admin/work-collaborations/{id}/ratings [get]
func (c *WorkAgreementController) AdminWorkRatings(ctx *gin.Context) {
	c.workRatings(ctx)
}

func (c *WorkAgreementController) workRatings(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	agreement, err := c.service.ReadWork(ctx.Request.Context(), token, workAgreementRole(ctx), id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	if !agreement.HasWorkCollaboration() || agreement.Work.Ratings == nil {
		controllers.RespondError(ctx, domainerrors.ErrAgreementNotFound)
		return
	}
	ratings := make([]WorkRatingResponse, 0, len(agreement.Work.Ratings))
	for _, rating := range agreement.Work.Ratings {
		ratings = append(ratings, WorkRatingResponse{Role: rating.Role, Score: rating.Score, Comment: rating.Comment})
	}
	respondJobApplication(ctx, http.StatusOK, ratings, nil)
}

// @Summary Read a work agreement
// @Tags Employer work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id} [get]
func (c *WorkAgreementController) EmployerWorkDetail(ctx *gin.Context) {
	c.readWork(ctx, false)
}

// @Summary List work agreements for the signed-in account
// @Tags Employer work agreements
// @Security BearerAuth
// @Produce json
// @Param status query string false "Agreement status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} WorkAgreementSummaryResponse
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements [get]
func (c *WorkAgreementController) EmployerWorkList(ctx *gin.Context) {
	c.listWork(ctx, entities.WorkNegotiations)
}

// @Summary Read a work agreement
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id} [get]
func (c *WorkAgreementController) SeekerWorkDetail(ctx *gin.Context) {
	c.readWork(ctx, false)
}

// @Summary List work agreements for the signed-in account
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Produce json
// @Param status query string false "Agreement status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} WorkAgreementSummaryResponse
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements [get]
func (c *WorkAgreementController) SeekerWorkList(ctx *gin.Context) {
	c.listWork(ctx, entities.WorkNegotiations)
}

// @Summary Read a work agreement
// @Tags Parent work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /parents/work-agreements/{id} [get]
func (c *WorkAgreementController) ParentWorkDetail(ctx *gin.Context) {
	c.readWork(ctx, false)
}

// @Summary Read a work agreement
// @Tags Admin work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkAgreementResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /admin/work-agreements/{id} [get]
func (c *WorkAgreementController) AdminWorkDetail(ctx *gin.Context) {
	c.readWork(ctx, false)
}

// @Summary Read a work collaboration after final approval
// @Tags Employer work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations/{id} [get]
func (c *WorkAgreementController) EmployerWorkCollaborationDetail(ctx *gin.Context) {
	c.readWork(ctx, true)
}

// @Summary List work collaborations for the signed-in account
// @Tags Employer work collaborations
// @Security BearerAuth
// @Produce json
// @Param status query string false "Collaboration status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} WorkAgreementSummaryResponse
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /employer/work-collaborations [get]
func (c *WorkAgreementController) EmployerWorkCollaborationList(ctx *gin.Context) {
	c.listWork(ctx, entities.WorkCollaborations)
}

// @Summary Read a work collaboration after final approval
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations/{id} [get]
func (c *WorkAgreementController) SeekerWorkCollaborationDetail(ctx *gin.Context) {
	c.readWork(ctx, true)
}

// @Summary List work collaborations for the signed-in account
// @Tags Job seeker work collaborations
// @Security BearerAuth
// @Produce json
// @Param status query string false "Collaboration status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} WorkAgreementSummaryResponse
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-collaborations [get]
func (c *WorkAgreementController) SeekerWorkCollaborationList(ctx *gin.Context) {
	c.listWork(ctx, entities.WorkCollaborations)
}

// @Summary Read a work collaboration after final approval
// @Tags Admin work collaborations
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} WorkCollaborationResponse
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /admin/work-collaborations/{id} [get]
func (c *WorkAgreementController) AdminWorkCollaborationDetail(ctx *gin.Context) {
	c.readWork(ctx, true)
}
