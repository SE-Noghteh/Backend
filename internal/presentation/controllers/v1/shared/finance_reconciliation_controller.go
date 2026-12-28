package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/presentation/controllers"
)

type financeReconciliationError = controllers.ErrorResponse

// @Summary List employer checkout attempts for reconciliation
// @Tags Admin finance
// @Security BearerAuth
// @Produce json
// @Param owner_id query int false "Employer ID"
// @Param status query string false "Checkout status" Enums(pending,paid,failed,requires_reconciliation,refunded)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceAdminTopUp
// @Failure 400,401,500 {object} financeReconciliationError
// @Router /admin/finance/top-ups [get]
func (c *FinanceController) AdminTopUps(ctx *gin.Context) {
	var filters entities.FinanceAdminFilter
	if !readFinanceAdminFilter(ctx, &filters) {
		return
	}
	out, err := c.service.AdminTopUps(ctx.Request.Context(), filters)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Reverify a flagged checkout or record an external refund
// @Description Verification can credit only the exact payment amount confirmed by the gateway. A refund requires an external reference and records the outcome without crediting the wallet.
// @Tags Admin finance
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Payment ID"
// @Param body body entities.FinanceTopUpDecision true "Action, reason and optional refund reference"
// @Success 200 {object} entities.FinanceTopUp
// @Failure 400,401,404,409,500,503 {object} financeReconciliationError
// @Router /admin/finance/top-ups/{id}/reconciliation [put]
func (c *FinanceController) ResolveTopUp(ctx *gin.Context) {
	admin, ok := c.financeAdmin(ctx)
	if !ok {
		return
	}
	var input entities.FinanceTopUpDecision
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.ResolveTopUp(ctx.Request.Context(), ctx.Param("id"), admin, input)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary List recorded wallet ledger events
// @Tags Admin finance
// @Security BearerAuth
// @Produce json
// @Param side query string false "Owner role" Enums(employer,job_seeker)
// @Param owner_id query int false "Owner ID"
// @Param status query string false "Event status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceAuditEvent
// @Failure 400,401,500 {object} financeReconciliationError
// @Router /admin/finance/ledger [get]
func (c *FinanceController) AuditEvents(ctx *gin.Context) {
	var filters entities.FinanceAdminFilter
	if !readFinanceAdminFilter(ctx, &filters) {
		return
	}
	out, err := c.service.AuditEvents(ctx.Request.Context(), filters)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Close and settle a funded work contract after the delivery deadline
// @Description Credits the signed shares of approved versions minus amounts already released. Returns the rest of the escrow to the employer. A submission still awaiting review blocks partial settlement. The reason is required and must be repeated on retries.
// @Tags Admin finance
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Work contract ID" minimum(1)
// @Param body body entities.FinancePartialSettlementInput true "Recorded reason for partial settlement"
// @Success 200 {object} entities.FinanceContractStatement
// @Failure 400,401,404,409,500 {object} financeReconciliationError
// @Router /admin/finance/contracts/{id}/partial-settlement [post]
func (c *FinanceController) ResolvePartialWork(ctx *gin.Context) {
	id, ok := financeID(ctx)
	if !ok {
		return
	}
	admin, ok := c.financeAdmin(ctx)
	if !ok {
		return
	}
	var input entities.FinancePartialSettlementInput
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.ResolvePartialWork(ctx.Request.Context(), id, admin, input.Reason)
	respondJobApplication(ctx, http.StatusOK, out, err)
}
