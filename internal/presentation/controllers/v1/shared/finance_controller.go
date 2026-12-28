package shared

import (
	"html/template"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type FinanceController struct{ service *service.FinanceService }

func NewFinanceController(service *service.FinanceService) *FinanceController {
	return &FinanceController{service: service}
}

const financeOwnerKey = "financeOwner"

func (c *FinanceController) Require(side string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		token, ok := middleware.BearerToken(ctx)
		if !ok {
			controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
			return
		}
		owner, err := c.service.Owner(ctx.Request.Context(), token, side)
		if err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		ctx.Set(financeOwnerKey, owner)
		ctx.Next()
	}
}

func financeOwner(ctx *gin.Context) entities.FinanceOwner {
	return ctx.MustGet(financeOwnerKey).(entities.FinanceOwner)
}

func financeID(ctx *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidFinanceInput)
		return 0, false
	}
	return id, true
}

func financePageLimit(limit int) int {
	if limit == 0 {
		return 20
	}
	return limit
}

// @Summary Get the employer wallet overview
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Success 200 {object} entities.EmployerFinanceSummary
// @Failure 401,403,500 {object} controllers.ErrorResponse
// @Router /employer/finance/summary [get]
func (c *FinanceController) EmployerSummary(ctx *gin.Context) {
	out, err := c.service.EmployerSummary(ctx.Request.Context(), financeOwner(ctx).ID)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Get withdrawable earnings, escrow and pending payouts
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Success 200 {object} entities.SeekerFinanceSummary
// @Failure 401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/finance/summary [get]
func (c *FinanceController) SeekerSummary(ctx *gin.Context) {
	out, err := c.service.SeekerSummary(ctx.Request.Context(), financeOwner(ctx).ID)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Start an employer wallet top-up
// @Description Use purpose wallet with amount_toman, publication to calculate the shortfall for one posting, or contract with contract_id to calculate the signed work contract shortfall. After checkout, confirm status and retry the original publication or funding action if needed. Retry with the same Idempotency-Key.
// @Tags Employer finance
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param Idempotency-Key header string true "Stable request key" maxlength(128)
// @Param body body entities.FinanceTopUpInput true "Top-up purpose and amount or contract"
// @Success 200 {object} entities.FinanceTopUp
// @Failure 400,401,403,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/finance/top-ups [post]
func (c *FinanceController) StartTopUp(ctx *gin.Context) {
	var input entities.FinanceTopUpInput
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.StartTopUp(ctx.Request.Context(), financeOwner(ctx).ID, ctx.GetHeader("Idempotency-Key"), input)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Get the status of an employer top-up
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path string true "Payment ID"
// @Success 200 {object} entities.FinanceTopUp
// @Failure 401,403,404,500 {object} controllers.ErrorResponse
// @Router /employer/finance/top-ups/{id} [get]
func (c *FinanceController) TopUp(ctx *gin.Context) {
	out, err := c.service.TopUpStatus(ctx.Request.Context(), financeOwner(ctx).ID, ctx.Param("id"))
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Refresh the top-up status directly from the gateway
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path string true "Payment ID"
// @Success 200 {object} entities.FinanceTopUp
// @Failure 401,403,404,500,503 {object} controllers.ErrorResponse
// @Router /employer/finance/top-ups/{id}/verify [post]
func (c *FinanceController) RefreshTopUp(ctx *gin.Context) {
	out, err := c.service.RefreshTopUp(ctx.Request.Context(), financeOwner(ctx).ID, ctx.Param("id"))
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Verify a finance or contract checkout with the payment gateway
// @Description The callback takes a payment ID. The server independently checks status, amount and reference with its configured provider.
// @Tags Employer finance,Internship funding
// @Accept json
// @Produce json
// @Param body body paymentCallbackRequest true "Payment attempt identifier"
// @Success 200 {object} financeCallbackResponse
// @Failure 400,404,500,503 {object} controllers.ErrorResponse
// @Router /payments/callback/gateway [post]
func (c *FinanceController) GatewayCallback(ctx *gin.Context) {
	var input paymentCallbackRequest
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	status, err := c.service.ReconcileCheckout(ctx.Request.Context(), input.PaymentID)
	respondJobApplication(ctx, http.StatusOK, financeCallbackResponse{Status: status}, err)
}

type financeCallbackResponse struct {
	Status string `json:"status"`
}

// @Summary Reserve the full signed work contract amount from the employer wallet
// @Description Safe to retry. An unfunded result includes the exact shortfall. Start a top-up with purpose contract and the same contract ID if necessary.
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Work contract ID" minimum(1)
// @Success 200 {object} entities.FinanceFunding
// @Failure 400,401,403,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/finance/contracts/{id}/fund [post]
func (c *FinanceController) FundContract(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		out, err := c.service.FundContract(ctx.Request.Context(), financeOwner(ctx).ID, id)
		respondJobApplication(ctx, http.StatusOK, out, err)
	}
}

func (c *FinanceController) contractStatement(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		out, err := c.service.ContractStatement(ctx.Request.Context(), financeOwner(ctx), id)
		respondJobApplication(ctx, http.StatusOK, out, err)
	}
}

func (c *FinanceController) transactionList(ctx *gin.Context, invoices bool) {
	var filter entities.FinanceFilter
	if err := ctx.ShouldBindQuery(&filter); err != nil || filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		controllers.RespondError(ctx, domainerrors.ErrInvalidFinanceInput)
		return
	}
	filter.Limit = financePageLimit(filter.Limit)
	out, err := c.service.Transactions(ctx.Request.Context(), financeOwner(ctx), filter, invoices)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) transaction(ctx *gin.Context) {
	out, err := c.service.Transaction(ctx.Request.Context(), financeOwner(ctx), ctx.Param("id"), false)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) destinations(ctx *gin.Context) {
	out, err := c.service.Destinations(ctx.Request.Context(), financeOwner(ctx))
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) saveDestination(ctx *gin.Context) {
	var input entities.FinanceDestinationInput
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.SaveDestination(ctx.Request.Context(), financeOwner(ctx), input)
	respondJobApplication(ctx, http.StatusCreated, out, err)
}

func (c *FinanceController) defaultDestination(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		out, err := c.service.DefaultDestination(ctx.Request.Context(), financeOwner(ctx), id)
		respondJobApplication(ctx, http.StatusOK, out, err)
	}
}

func (c *FinanceController) deleteDestination(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		if err := c.service.DeleteDestination(ctx.Request.Context(), financeOwner(ctx), id); err != nil {
			controllers.RespondError(ctx, err)
			return
		}
		ctx.Status(http.StatusNoContent)
	}
}

func (c *FinanceController) createWithdrawal(ctx *gin.Context) {
	var input entities.FinanceWithdrawalInput
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.RequestWithdrawal(ctx.Request.Context(), financeOwner(ctx), ctx.GetHeader("Idempotency-Key"), input)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) withdrawalList(ctx *gin.Context) {
	var filters entities.FinanceAdminFilter
	if err := ctx.ShouldBindQuery(&filters); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidFinanceInput)
		return
	}
	out, err := c.service.Withdrawals(ctx.Request.Context(), financeOwner(ctx), financePageLimit(filters.Limit), filters.Offset)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) withdrawal(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		out, err := c.service.Withdrawal(ctx.Request.Context(), financeOwner(ctx), id)
		respondJobApplication(ctx, http.StatusOK, out, err)
	}
}

func (c *FinanceController) cancelWithdrawal(ctx *gin.Context) {
	if id, ok := financeID(ctx); ok {
		out, err := c.service.CancelWithdrawal(ctx.Request.Context(), financeOwner(ctx), id)
		respondJobApplication(ctx, http.StatusOK, out, err)
	}
}

// @Summary List printable publication and escrow invoices
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Param contract_id query int false "Contract ID"
// @Success 200 {object} entities.FinanceTransactionPage
// @Failure 400,401,403,500 {object} controllers.ErrorResponse
// @Router /employer/finance/invoices [get]
func (c *FinanceController) Invoices(ctx *gin.Context) { c.transactionList(ctx, true) }

// @Summary Print an employer invoice or save it as a PDF in the browser
// @Tags Employer finance
// @Security BearerAuth
// @Produce html
// @Param id path string true "Invoice ID from the invoice list"
// @Success 200 {string} string
// @Failure 401,403,404,500 {object} controllers.ErrorResponse
// @Router /employer/finance/invoices/{id}/print [get]
func (c *FinanceController) PrintInvoice(ctx *gin.Context) { c.print(ctx, true) }

func (c *FinanceController) print(ctx *gin.Context, invoice bool) {
	out, err := c.service.Transaction(ctx.Request.Context(), financeOwner(ctx), ctx.Param("id"), invoice)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Content-Type", "text/html; charset=utf-8")
	ctx.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	ctx.Header("X-Content-Type-Options", "nosniff")
	_ = financePrintTemplate.Execute(ctx.Writer, out)
}

var financePrintTemplate = template.Must(template.New("receipt").Parse(`<!doctype html>
<html lang="fa" dir="rtl"><meta charset="utf-8"><title>{{.Title}}</title>
<style>body{font:16px/1.7 system-ui,sans-serif;max-width:48rem;margin:3rem auto;padding:1rem}dt{font-weight:bold}dd{margin:0 0 1rem}li{margin:.5rem 0}</style>
<h1>{{.Title}}</h1><dl><dt>شناسه تراکنش</dt><dd><bdi>{{.ID}}</bdi></dd>
<dt>مبلغ</dt><dd>{{.AmountToman}} تومان</dd><dt>وضعیت</dt><dd>{{.Status}}</dd>
{{with .Reference}}<dt>شماره مرجع</dt><dd><bdi>{{.}}</bdi></dd>{{end}}
{{with .MaskedDestination}}<dt>مقصد</dt><dd><bdi>{{.}}</bdi></dd>{{end}}
{{with .BalanceAfterToman}}<dt>مانده پس از تراکنش</dt><dd>{{.}} تومان</dd>{{end}}</dl>
<h2>رویدادها</h2><ol>{{range .Timeline}}<li>{{.Status}} <bdi>{{.CreatedAt.Format "2006-01-02 15:04 MST"}}</bdi></li>{{end}}</ol></html>`))

// @Summary List bank destinations for administrative review
// @Tags Admin finance
// @Security BearerAuth
// @Produce json
// @Param side query string false "Owner role" Enums(employer, job_seeker)
// @Param owner_id query int false "Owner ID"
// @Param status query string false "Verification status" Enums(pending, verified, rejected)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceAdminDestination
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /admin/finance/destinations [get]
func (c *FinanceController) AdminDestinations(ctx *gin.Context) {
	var filters entities.FinanceAdminFilter
	if !readFinanceAdminFilter(ctx, &filters) {
		return
	}
	out, err := c.service.AdminDestinations(ctx.Request.Context(), filters)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Record verification of a destination after checking its owner externally
// @Description Supply an opaque verification_reference from the external identity and bank check when marking a destination verified.
// @Tags Admin finance
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Destination ID" minimum(1)
// @Param body body entities.FinanceDestinationDecision true "Decision and audit reason"
// @Success 200 {object} entities.FinanceAdminDestination
// @Failure 400,401,403,404,409,500 {object} controllers.ErrorResponse
// @Router /admin/finance/destinations/{id}/review [put]
func (c *FinanceController) ReviewDestination(ctx *gin.Context) {
	id, ok := financeID(ctx)
	if !ok {
		return
	}
	admin, ok := c.financeAdmin(ctx)
	if !ok {
		return
	}
	var input entities.FinanceDestinationDecision
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.ReviewBankDestination(ctx.Request.Context(), id, admin, input)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary List withdrawal requests for payout operations
// @Tags Admin finance
// @Security BearerAuth
// @Produce json
// @Param side query string false "Owner role" Enums(employer, job_seeker)
// @Param owner_id query int false "Owner ID"
// @Param status query string false "Withdrawal status"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceAdminWithdrawal
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /admin/finance/withdrawals [get]
func (c *FinanceController) AdminWithdrawals(ctx *gin.Context) {
	var filters entities.FinanceAdminFilter
	if !readFinanceAdminFilter(ctx, &filters) {
		return
	}
	out, err := c.service.AdminWithdrawals(ctx.Request.Context(), filters)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

// @Summary Record an externally verified bank payout result
// @Description Move requested to processing or rejected. Move processing to paid or failed. Reversal of paid requires a new bank reference. Only record failure after confirming the bank did not pay.
// @Tags Admin finance
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Withdrawal ID" minimum(1)
// @Param body body entities.FinanceWithdrawalDecision true "Withdrawal status, bank reference and reason"
// @Success 200 {object} entities.FinanceAdminWithdrawal
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /admin/finance/withdrawals/{id}/decision [put]
func (c *FinanceController) DecideWithdrawal(ctx *gin.Context) {
	id, ok := financeID(ctx)
	if !ok {
		return
	}
	admin, ok := c.financeAdmin(ctx)
	if !ok {
		return
	}
	var input entities.FinanceWithdrawalDecision
	if !ReceiveAccountJSON(ctx, &input) {
		return
	}
	out, err := c.service.ResolveWithdrawal(ctx.Request.Context(), id, admin, input)
	respondJobApplication(ctx, http.StatusOK, out, err)
}

func (c *FinanceController) financeAdmin(ctx *gin.Context) (string, bool) {
	username := middleware.CurrentAdmin(ctx)
	if username == "" {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return "", false
	}
	return username, true
}

func readFinanceAdminFilter(ctx *gin.Context, filters *entities.FinanceAdminFilter) bool {
	ctx.Header("Cache-Control", "no-store")
	if err := ctx.ShouldBindQuery(filters); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidFinanceInput)
		return false
	}
	filters.Limit = financePageLimit(filters.Limit)
	return true
}
