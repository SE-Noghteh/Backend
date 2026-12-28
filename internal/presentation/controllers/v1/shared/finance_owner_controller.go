package shared

import (
	"github.com/gin-gonic/gin"
	"zedlancer/backend/internal/presentation/controllers"
)

type financeErrorResponse = controllers.ErrorResponse

// @Summary Read the finance statement for an employer's contract
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.FinanceContractStatement
// @Failure 400,401,403,404,500 {object} financeErrorResponse
// @Router /employer/finance/contracts/{id} [get]
func (c *FinanceController) EmployerContractStatement(ctx *gin.Context) { c.contractStatement(ctx) }

// @Summary Read the finance statement for a job seeker's contract
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.FinanceContractStatement
// @Failure 400,401,404,500 {object} financeErrorResponse
// @Router /job-seekers/finance/contracts/{id} [get]
func (c *FinanceController) SeekerContractStatement(ctx *gin.Context) { c.contractStatement(ctx) }

// @Summary List wallet transactions
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param type query string false "Transaction category" Enums(wallet,publication_fee,escrow,release,refund,top_up,withdrawal)
// @Param status query string false "Filter by transaction status"
// @Param contract_id query int false "Contract ID"
// @Param from query string false "Inclusive UTC start day (YYYY-MM-DD)"
// @Param to query string false "Inclusive UTC end day (YYYY-MM-DD)"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {object} entities.FinanceTransactionPage
// @Failure 400,401,403,500 {object} financeErrorResponse
// @Router /employer/finance/transactions [get]
func (c *FinanceController) EmployerTransactions(ctx *gin.Context) { c.transactionList(ctx, false) }

// @Summary Read a transaction and its timeline
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path string true "Transaction ID"
// @Success 200 {object} entities.FinanceTransaction
// @Failure 401,403,404,500 {object} financeErrorResponse
// @Router /employer/finance/transactions/{id} [get]
func (c *FinanceController) EmployerTransaction(ctx *gin.Context) { c.transaction(ctx) }

// @Summary Get the print-ready transaction report
// @Tags Employer finance
// @Security BearerAuth
// @Produce html
// @Param id path string true "Transaction ID"
// @Success 200 {string} string
// @Failure 401,403,404,500 {object} financeErrorResponse
// @Router /employer/finance/transactions/{id}/report [get]
func (c *FinanceController) EmployerTransactionReport(ctx *gin.Context) { c.print(ctx, false) }

// @Summary List saved masked bank destinations
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Success 200 {array} entities.FinanceDestination
// @Failure 401,403,500 {object} financeErrorResponse
// @Router /employer/finance/destinations [get]
func (c *FinanceController) EmployerDestinations(ctx *gin.Context) { c.destinations(ctx) }

// @Summary Save a bank card or Sheba destination for verification
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Description Only the last four digits are retained. The Iranian Sheba starts with IR. New destinations require verification before withdrawal.
// @Accept json
// @Param body body entities.FinanceDestinationInput true "Destination details"
// @Success 201 {object} entities.FinanceDestination
// @Failure 400,401,403,500 {object} financeErrorResponse
// @Router /employer/finance/destinations [post]
func (c *FinanceController) EmployerSaveDestination(ctx *gin.Context) { c.saveDestination(ctx) }

// @Summary Set the default withdrawal destination
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Destination ID" minimum(1)
// @Success 200 {object} entities.FinanceDestination
// @Failure 400,401,403,404,500 {object} financeErrorResponse
// @Router /employer/finance/destinations/{id}/default [put]
func (c *FinanceController) EmployerDefaultDestination(ctx *gin.Context) { c.defaultDestination(ctx) }

// @Summary Remove a saved withdrawal destination
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Destination ID" minimum(1)
// @Success 204
// @Failure 400,401,403,404,409,500 {object} financeErrorResponse
// @Router /employer/finance/destinations/{id} [delete]
func (c *FinanceController) EmployerDeleteDestination(ctx *gin.Context) { c.deleteDestination(ctx) }

// @Summary Reserve wallet balance and request a withdrawal
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Description Simulated withdrawals start as processing and reserve available wallet funds. A saved destination is optional. Only an administrator can mark the request completed.
// @Accept json
// @Param Idempotency-Key header string true "Stable request key" maxlength(128)
// @Param body body entities.FinanceWithdrawalInput true "Amount and optional saved destination"
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,402,403,404,409,500 {object} financeErrorResponse
// @Router /employer/finance/withdrawals [post]
func (c *FinanceController) EmployerCreateWithdrawal(ctx *gin.Context) { c.createWithdrawal(ctx) }

// @Summary List withdrawal requests
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceWithdrawal
// @Failure 400,401,403,500 {object} financeErrorResponse
// @Router /employer/finance/withdrawals [get]
func (c *FinanceController) EmployerWithdrawals(ctx *gin.Context) { c.withdrawalList(ctx) }

// @Summary Read a withdrawal request
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Withdrawal ID" minimum(1)
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,403,404,500 {object} financeErrorResponse
// @Router /employer/finance/withdrawals/{id} [get]
func (c *FinanceController) EmployerWithdrawal(ctx *gin.Context) { c.withdrawal(ctx) }

// @Summary Cancel an outstanding simulated withdrawal
// @Tags Employer finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Withdrawal ID" minimum(1)
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,403,404,409,500 {object} financeErrorResponse
// @Router /employer/finance/withdrawals/{id}/cancel [post]
func (c *FinanceController) EmployerCancelWithdrawal(ctx *gin.Context) { c.cancelWithdrawal(ctx) }

// @Summary List wallet transactions
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param type query string false "Transaction category" Enums(deposits,withdrawals,in_progress,release,withdrawal)
// @Param status query string false "Filter by transaction status"
// @Param contract_id query int false "Contract ID"
// @Param from query string false "Inclusive UTC start day (YYYY-MM-DD)"
// @Param to query string false "Inclusive UTC end day (YYYY-MM-DD)"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {object} entities.FinanceTransactionPage
// @Failure 400,401,500 {object} financeErrorResponse
// @Router /job-seekers/finance/transactions [get]
func (c *FinanceController) SeekerTransactions(ctx *gin.Context) { c.transactionList(ctx, false) }

// @Summary Read a transaction and its timeline
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path string true "Transaction ID"
// @Success 200 {object} entities.FinanceTransaction
// @Failure 401,404,500 {object} financeErrorResponse
// @Router /job-seekers/finance/transactions/{id} [get]
func (c *FinanceController) SeekerTransaction(ctx *gin.Context) { c.transaction(ctx) }

// @Summary Get the print-ready transaction report
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce html
// @Param id path string true "Transaction ID"
// @Success 200 {string} string
// @Failure 401,404,500 {object} financeErrorResponse
// @Router /job-seekers/finance/transactions/{id}/report [get]
func (c *FinanceController) SeekerTransactionReport(ctx *gin.Context) { c.print(ctx, false) }

// @Summary List saved masked bank destinations
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Success 200 {array} entities.FinanceDestination
// @Failure 401,500 {object} financeErrorResponse
// @Router /job-seekers/finance/destinations [get]
func (c *FinanceController) SeekerDestinations(ctx *gin.Context) { c.destinations(ctx) }

// @Summary Save a bank card or Sheba destination for verification
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Description Only the last four digits are retained. The Iranian Sheba starts with IR. New destinations require verification before withdrawal.
// @Accept json
// @Param body body entities.FinanceDestinationInput true "Destination details"
// @Success 201 {object} entities.FinanceDestination
// @Failure 400,401,500 {object} financeErrorResponse
// @Router /job-seekers/finance/destinations [post]
func (c *FinanceController) SeekerSaveDestination(ctx *gin.Context) { c.saveDestination(ctx) }

// @Summary Set the default withdrawal destination
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Destination ID" minimum(1)
// @Success 200 {object} entities.FinanceDestination
// @Failure 400,401,404,500 {object} financeErrorResponse
// @Router /job-seekers/finance/destinations/{id}/default [put]
func (c *FinanceController) SeekerDefaultDestination(ctx *gin.Context) { c.defaultDestination(ctx) }

// @Summary Remove a saved withdrawal destination
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Destination ID" minimum(1)
// @Success 204
// @Failure 400,401,404,409,500 {object} financeErrorResponse
// @Router /job-seekers/finance/destinations/{id} [delete]
func (c *FinanceController) SeekerDeleteDestination(ctx *gin.Context) { c.deleteDestination(ctx) }

// @Summary Reserve wallet balance and request a withdrawal
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Description Simulated withdrawals start as processing and reserve available wallet funds. A saved destination is optional. Only an administrator can mark the request completed.
// @Accept json
// @Param Idempotency-Key header string true "Stable request key" maxlength(128)
// @Param body body entities.FinanceWithdrawalInput true "Amount and optional saved destination"
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,402,403,404,409,500 {object} financeErrorResponse
// @Router /job-seekers/finance/withdrawals [post]
func (c *FinanceController) SeekerCreateWithdrawal(ctx *gin.Context) { c.createWithdrawal(ctx) }

// @Summary List withdrawal requests
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0)
// @Success 200 {array} entities.FinanceWithdrawal
// @Failure 400,401,500 {object} financeErrorResponse
// @Router /job-seekers/finance/withdrawals [get]
func (c *FinanceController) SeekerWithdrawals(ctx *gin.Context) { c.withdrawalList(ctx) }

// @Summary Read a withdrawal request
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Withdrawal ID" minimum(1)
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,404,500 {object} financeErrorResponse
// @Router /job-seekers/finance/withdrawals/{id} [get]
func (c *FinanceController) SeekerWithdrawal(ctx *gin.Context) { c.withdrawal(ctx) }

// @Summary Cancel an outstanding simulated withdrawal
// @Tags Job seeker finance
// @Security BearerAuth
// @Produce json
// @Param id path int true "Withdrawal ID" minimum(1)
// @Success 200 {object} entities.FinanceWithdrawal
// @Failure 400,401,404,409,500 {object} financeErrorResponse
// @Router /job-seekers/finance/withdrawals/{id}/cancel [post]
func (c *FinanceController) SeekerCancelWithdrawal(ctx *gin.Context) { c.cancelWithdrawal(ctx) }
