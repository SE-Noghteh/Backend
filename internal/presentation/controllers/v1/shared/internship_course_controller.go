package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

// @Summary List finalized interns in one of your internship courses
// @Description The posting ID is the course ID. Each row represents an independent contract, with its own status, dates and delivery progress. The employer can list courses using GET /employer/postings?opportunity_type=internship.
// @Tags Internship courses
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship posting ID" minimum(1)
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Offset" default(0) minimum(0)
// @Success 200 {object} entities.InternshipEnrollmentPage
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/enrollments [get]
func (c *WorkAgreementController) EmployerInternshipEnrollments(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if ok {
		c.internshipEnrollments(ctx, token, enums.RoleIndividualEmployer, id)
	}
}

// @Summary List your internship enrollments
// @Description Lists the signed-in intern's finalized contracts. Each contract ID opens that intern's own agreement, delivery progress and activity history.
// @Tags Internship courses
// @Security BearerAuth
// @Produce json
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Offset" default(0) minimum(0)
// @Success 200 {object} entities.InternshipEnrollmentPage
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/internships [get]
func (c *WorkAgreementController) SeekerInternshipEnrollments(ctx *gin.Context) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	c.internshipEnrollments(ctx, token, enums.RoleJobSeeker, 0)
}

func (c *WorkAgreementController) internshipEnrollments(ctx *gin.Context, token string, role enums.AccountRole, postingID uint64) {
	var paging struct {
		Limit  int `form:"limit,default=20" binding:"min=1,max=100"`
		Offset int `form:"offset" binding:"min=0"`
	}
	if err := ctx.ShouldBindQuery(&paging); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	enrollments, err := c.service.InternshipEnrollments(ctx.Request.Context(), token, role, postingID, paging.Limit, paging.Offset)
	respondJobApplication(ctx, http.StatusOK, enrollments, err)
}

// @Summary Add a periodic internship activity report
// @Description The intern or employer records an activity period against one active internship contract. The report is visible to the parties to this contract.
// @Tags Internship execution
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param request body entities.InternshipActivityInput true "Period, activities, learning and feedback"
// @Success 201 {object} entities.InternshipActivity
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-activities [post]
func (c *WorkAgreementController) RecordInternshipActivity(ctx *gin.Context) {
	var input entities.InternshipActivityInput
	c.workflowMutation(ctx, entities.RecordInternshipActivity, entities.AgreementCommand{InternshipActivity: &input}, &input, "", http.StatusCreated)
}

// @Summary Request a change to an internship contract field
// @Description The intern can comment on general terms or a specific stage before signing. Send a stable stage_id for stage fields. Comments remain open until the employer responds in a revised contract.
// @Tags Internship agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param request body entities.InternshipCommentInput true "Revision, field, proposed change and reason"
// @Success 201 {object} entities.InternshipComment
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-comments [post]
func (c *WorkAgreementController) CommentInternship(ctx *gin.Context) {
	var input entities.InternshipCommentInput
	c.workflowMutation(ctx, entities.CommentInternshipAgreement, entities.AgreementCommand{InternshipComment: &input}, &input, "", http.StatusCreated)
}

// @Summary Return a revised internship contract to the intern
// @Description The employer supplies the full revised snapshot and a separate resolution for every open comment on the current revision. An amended field must change. A rejected request requires a reason. The revision is reviewed and signed again.
// @Tags Internship agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param request body entities.InternshipRevisionInput true "Replacement terms and comment resolutions"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,422,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-revision [put]
func (c *WorkAgreementController) ReviseInternship(ctx *gin.Context) {
	var input entities.InternshipRevisionInput
	c.workflowMutation(ctx, entities.ReviseInternshipAgreement, entities.AgreementCommand{InternshipRevision: &input}, &input, "", http.StatusOK)
}

// @Summary Withdraw from internship contract negotiations
// @Description Either party can withdraw before final signature with a reason. The place becomes available and the application closes.
// @Tags Internship agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param request body entities.AgreementReasonInput true "Withdrawal reason"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-withdrawal [put]
func (c *WorkAgreementController) WithdrawInternship(ctx *gin.Context) {
	var input entities.AgreementReasonInput
	c.workflowMutation(ctx, entities.WithdrawInternshipAgreement, entities.AgreementCommand{Reason: &input}, &input, "", http.StatusOK)
}

// @Summary Download the completed internship certificate
// @Description Available to the employer and intern when the contract promises a certificate and all stages and payments have completed. Returns a downloadable certificate record in JSON.
// @Tags Internship completion
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Success 200 {object} entities.InternshipCertificate
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-certificate [get]
func (c *WorkAgreementController) InternshipCertificate(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	certificate, err := c.service.InternshipCertificate(ctx.Request.Context(), token, id)
	if err == nil {
		ctx.Header("Content-Disposition", "attachment; filename=internship-certificate.json")
	}
	respondJobApplication(ctx, http.StatusOK, certificate, err)
}

// @Summary Verify an internship certificate code
// @Description Returns verification status, course title and issue date for a known code.
// @Tags Internship completion
// @Produce json
// @Param code path string true "Certificate verification code"
// @Success 200 {object} entities.InternshipCertificateVerification
// @Failure 404,500 {object} controllers.ErrorResponse
// @Router /internship-certificates/{code} [get]
func (c *WorkAgreementController) VerifyInternshipCertificate(ctx *gin.Context) {
	verification, err := c.service.VerifyInternshipCertificate(ctx.Request.Context(), ctx.Param("code"))
	respondJobApplication(ctx, http.StatusOK, verification, err)
}

// @Summary Request a deadline extension for a stage or the whole internship
// @Description Either party can propose an extension. Omit stage_id to extend the course. A stage extension must end within the course and preserve the order of the stages.
// @Tags Internship execution
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Param request body entities.InternshipDeadlineInput true "New deadline and reason"
// @Success 201 {object} entities.InternshipDeadlineRequest
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-deadlines [post]
func (c *WorkAgreementController) RequestInternshipDeadline(ctx *gin.Context) {
	var input entities.InternshipDeadlineInput
	c.workflowMutation(ctx, entities.RequestInternshipDeadline, entities.AgreementCommand{InternshipDeadline: &input}, &input, "", http.StatusCreated)
}

// @Summary Approve or reject an internship deadline extension
// @Description Only the other party can decide a pending request. Rejecting requires a reason. The original signed dates remain visible in the contract.
// @Tags Internship execution
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Param requestId path int true "Extension request ID" minimum(1)
// @Param request body entities.InternshipDeadlineDecision true "Decision and reason"
// @Success 200 {object} entities.InternshipDeadlineRequest
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-deadlines/{requestId}/decision [put]
func (c *WorkAgreementController) DecideInternshipDeadline(ctx *gin.Context) {
	var input entities.InternshipDeadlineDecision
	c.workflowMutation(ctx, entities.DecideInternshipDeadline, entities.AgreementCommand{InternshipDeadlineDecision: &input}, &input, "requestId", http.StatusOK)
}

// @Summary Close an incomplete internship after its deadline
// @Description The employer can close after the course deadline if there are no pending reviews, extensions or disputes. Approved stages determine the earned stipend. The remaining balance stays held until the admin records its transfer.
// @Tags Internship completion
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Param request body entities.AgreementReasonInput true "Reason for closing"
// @Success 200 {object} entities.InternshipPartialCompletion
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-partial-completion [put]
func (c *WorkAgreementController) CloseInternshipPartially(ctx *gin.Context) {
	var input entities.AgreementReasonInput
	c.workflowMutation(ctx, entities.CloseInternshipPartially, entities.AgreementCommand{Reason: &input}, &input, "", http.StatusOK)
}

// @Summary Download the signed internship agreement
// @Description Returns the signed revision with its original terms, delivery plan, approval history, and both signatures. Available to authorized parties, linked parents and administrators.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Success 200 {object} entities.AgreementVersion
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-agreement [get]
func (c *WorkAgreementController) DownloadInternshipAgreement(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	agreement, err := c.service.Read(ctx.Request.Context(), token, id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	if agreement.Workflow != nil {
		for _, version := range agreement.Workflow.Versions {
			if version.ID == agreement.ActiveVersionID && version.Internship != nil && version.SignedAt != nil {
				ctx.Header("Content-Disposition", "attachment; filename=internship-agreement.json")
				respondJobApplication(ctx, http.StatusOK, version, nil)
				return
			}
		}
	}
	controllers.RespondError(ctx, domainerrors.ErrAgreementNotFound)
}
