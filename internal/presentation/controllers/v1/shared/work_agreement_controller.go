package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type WorkAgreementController struct{ service usecase.WorkAgreementService }

func NewWorkAgreementController(service usecase.WorkAgreementService) *WorkAgreementController {
	return &WorkAgreementController{service: service}
}

type agreementDecisionRequest struct {
	Decision entities.JobApplicationDecision `json:"decision" binding:"required,oneof=approve reject" swaggertype:"string" enums:"approve,reject"`
	// Required for the current revision of a staged or final-only internship contract.
	VersionID uint64 `json:"version_id,omitempty"`
	Reason    string `json:"reason,omitempty" maxLength:"1000"`
}

type paymentCallbackRequest struct {
	PaymentID string `json:"payment_id" binding:"required"`
}
type paymentCallbackResponse struct {
	Status entities.WorkPaymentStatus `json:"status"`
}

func agreementAccess(ctx *gin.Context) (string, uint64, bool) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return "", 0, false
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return "", 0, false
	}
	return token, id, true
}

// Read godoc
// @Summary Read an internship contract or a work contract from the shared contract list
// @Description Available to the employer, selected job seeker, associated parent or admin. Use the role-specific work agreement and collaboration details for the current work flow.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /contracts/{id} [get]
func (c *WorkAgreementController) Read(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	agreement, err := c.service.Read(ctx.Request.Context(), token, id)
	respondJobApplication(ctx, http.StatusOK, agreement, err)
}

// SeekerDecision godoc
// @Summary Approve or decline an internship agreement as the selected job seeker
// @Tags Internship agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param decision body agreementDecisionRequest true "Job seeker's decision"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/contracts/{id}/decision [put]
func (c *WorkAgreementController) SeekerDecision(ctx *gin.Context) {
	c.decide(ctx, enums.RoleJobSeeker)
}

// ParentDecision godoc
// @Summary Approve or decline the selected child's internship agreement
// @Tags Internship agreements
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param decision body agreementDecisionRequest true "Parent decision on the saved agreement"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /parents/contract-approvals/{id}/decision [put]
func (c *WorkAgreementController) ParentDecision(ctx *gin.Context) {
	c.decide(ctx, enums.RoleParent)
}

func (c *WorkAgreementController) decide(ctx *gin.Context, role enums.AccountRole) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	var request agreementDecisionRequest
	if !ReceiveAccountJSON(ctx, &request) {
		return
	}
	agreement, err := c.service.Decide(ctx.Request.Context(), token, role, id, request.Decision, request.Reason, request.VersionID)
	respondJobApplication(ctx, http.StatusOK, agreement, err)
}

// Cancel godoc
// @Summary Cancel an internship agreement before the job seeker decides
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/cancellation [put]
func (c *WorkAgreementController) Cancel(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	agreement, err := c.service.Decide(ctx.Request.Context(), token, enums.RoleIndividualEmployer, id, entities.RejectJobApplication, "", 0)
	respondJobApplication(ctx, http.StatusOK, agreement, err)
}

// Pay godoc
// @Summary Fund the internship stipend
// @Description New internship plans require the full stipend before execution. Retry with the same idempotency key. Legacy installment plans retain their checkout behavior.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param Idempotency-Key header string true "Stable payment attempt key" maxlength(128)
// @Success 200 {object} entities.WorkPayment
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/payments [post]
func (c *WorkAgreementController) Pay(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	payment, err := c.service.Pay(ctx.Request.Context(), token, id, ctx.GetHeader("Idempotency-Key"))
	respondJobApplication(ctx, http.StatusOK, payment, err)
}

// Callback godoc
// @Summary Reconcile an internship payment or historical work checkout
// @Description The gateway verifies each attempt. A timely verified internship payment is applied to the installment. Newly verified work checkouts are marked for reconciliation.
// @Tags Internship agreements
// @Accept json
// @Produce json
// @Param request body paymentCallbackRequest true "Payment attempt identifier"
// @Success 200 {object} paymentCallbackResponse
// @Failure 400,404,500,503 {object} controllers.ErrorResponse
// @Router /payments/callback/gateway [post]
func (c *WorkAgreementController) Callback(ctx *gin.Context) {
	var request paymentCallbackRequest
	if !ReceiveAccountJSON(ctx, &request) {
		return
	}
	payment, err := c.service.Confirm(ctx.Request.Context(), request.PaymentID)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	respondJobApplication(ctx, http.StatusOK, paymentCallbackResponse{Status: payment.Status}, nil)
}

// SeekerList godoc
// @Summary List the signed-in job seeker’s shared contracts
// @Description Includes internship and work contracts. Use the dedicated work lists for the current work flow.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by agreement status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} entities.WorkAgreement
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/contracts [get]
func (c *WorkAgreementController) SeekerList(ctx *gin.Context) {
	c.list(ctx, enums.RoleJobSeeker, entities.AllAgreements)
}

// ParentList godoc
// @Summary List contract approvals for linked children
// @Description Use status=pending to find agreements waiting for parental approval.
// @Tags Parents
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by agreement status (pending is shorthand for awaiting_parent_approval)"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} entities.WorkAgreement
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /parents/contract-approvals [get]
func (c *WorkAgreementController) ParentList(ctx *gin.Context) {
	c.list(ctx, enums.RoleParent, entities.AllAgreements)
}

// EmployerList godoc
// @Summary List the signed-in employer’s shared contracts
// @Description Includes internship and work contracts. Use the dedicated work lists for the current work flow.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by agreement status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} entities.WorkAgreement
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /employer/contracts [get]
func (c *WorkAgreementController) EmployerList(ctx *gin.Context) {
	c.list(ctx, enums.RoleIndividualEmployer, entities.AllAgreements)
}

// AdminList godoc
// @Summary List work and internship contracts across accounts
// @Description Use the status filter to find active or historical contracts.
// @Tags Admin
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by agreement status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {array} entities.WorkAgreement
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /admin/contracts [get]
func (c *WorkAgreementController) AdminList(ctx *gin.Context) {
	c.list(ctx, enums.RoleAdmin, entities.AllAgreements)
}

func (c *WorkAgreementController) list(ctx *gin.Context, role enums.AccountRole, scope entities.AgreementListScope) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	var query struct {
		Status entities.WorkAgreementStatus `form:"status"`
		Limit  int                          `form:"limit,default=20" binding:"min=1,max=100"`
		Offset int                          `form:"offset" binding:"min=0"`
	}
	if err := controllers.ReceiveQuery(ctx, &query); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	if role == enums.RoleParent && query.Status == "pending" {
		query.Status = entities.AwaitingParentApproval
	}
	agreements, err := c.service.List(ctx.Request.Context(), token, role, query.Status, query.Limit, query.Offset, scope)
	if err != nil || scope == entities.AllAgreements {
		respondJobApplication(ctx, http.StatusOK, agreements, err)
		return
	}
	summaries := make([]WorkAgreementSummaryResponse, 0, len(agreements))
	for i := range agreements {
		summaries = append(summaries, workSummary(&agreements[i]))
	}
	respondJobApplication(ctx, http.StatusOK, summaries, nil)
}

// JobSeekerCollaborations godoc
// @Summary List the signed-in job seeker's collaboration cards
// @Description Shows the agreement title, employer name, posting type, delivery deadline, status, and workflow progress. Active count is independent of the selected tab. Use contract_id with GET /contracts/{id}.
// @Tags Job seekers
// @Security BearerAuth
// @Produce json
// @Param tab query string false "Collaboration tab" Enums(all,active,completed,cancelled) default(all)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {object} entities.JobSeekerCollaborationPage
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/collaborations [get]
func (c *WorkAgreementController) JobSeekerCollaborations(ctx *gin.Context) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	var filters entities.JobSeekerCollaborationFilters
	if err := controllers.ReceiveQuery(ctx, &filters); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	page, err := c.service.JobSeekerCollaborations(ctx.Request.Context(), token, filters)
	respondJobApplication(ctx, http.StatusOK, page, err)
}
