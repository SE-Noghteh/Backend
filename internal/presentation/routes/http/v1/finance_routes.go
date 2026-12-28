package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

func SetUpFinanceRoutes(v1 *gin.RouterGroup, c *shared.FinanceController) {
	if c == nil {
		return
	}
	employer := v1.Group("/employer/finance", c.Require(entities.FinanceEmployer))
	employer.GET("/summary", c.EmployerSummary)
	employer.POST("/top-ups", c.StartTopUp)
	employer.GET("/top-ups/:id", c.TopUp)
	employer.POST("/top-ups/:id/verify", c.RefreshTopUp)
	employer.POST("/contracts/:id/fund", c.FundContract)
	employer.GET("/contracts/:id", c.EmployerContractStatement)
	employer.GET("/invoices", c.Invoices)
	employer.GET("/invoices/:id/print", c.PrintInvoice)

	seeker := v1.Group("/job-seekers/finance", c.Require(entities.FinanceSeeker))
	seeker.GET("/summary", c.SeekerSummary)
	seeker.GET("/contracts/:id", c.SeekerContractStatement)

	employer.GET("/transactions", c.EmployerTransactions)
	employer.GET("/transactions/:id", c.EmployerTransaction)
	employer.GET("/transactions/:id/report", c.EmployerTransactionReport)
	employer.GET("/destinations", c.EmployerDestinations)
	employer.POST("/destinations", c.EmployerSaveDestination)
	employer.PUT("/destinations/:id/default", c.EmployerDefaultDestination)
	employer.DELETE("/destinations/:id", c.EmployerDeleteDestination)
	employer.POST("/withdrawals", c.EmployerCreateWithdrawal)
	employer.GET("/withdrawals", c.EmployerWithdrawals)
	employer.GET("/withdrawals/:id", c.EmployerWithdrawal)
	employer.POST("/withdrawals/:id/cancel", c.EmployerCancelWithdrawal)

	seeker.GET("/transactions", c.SeekerTransactions)
	seeker.GET("/transactions/:id", c.SeekerTransaction)
	seeker.GET("/transactions/:id/report", c.SeekerTransactionReport)
	seeker.GET("/destinations", c.SeekerDestinations)
	seeker.POST("/destinations", c.SeekerSaveDestination)
	seeker.PUT("/destinations/:id/default", c.SeekerDefaultDestination)
	seeker.DELETE("/destinations/:id", c.SeekerDeleteDestination)
	seeker.POST("/withdrawals", c.SeekerCreateWithdrawal)
	seeker.GET("/withdrawals", c.SeekerWithdrawals)
	seeker.GET("/withdrawals/:id", c.SeekerWithdrawal)
	seeker.POST("/withdrawals/:id/cancel", c.SeekerCancelWithdrawal)
}

func setUpFinanceAdminRoutes(admin *gin.RouterGroup, c *shared.FinanceController) {
	if c == nil {
		return
	}
	finance := admin.Group("/finance")
	finance.GET("/destinations", c.AdminDestinations)
	finance.PUT("/destinations/:id/review", c.ReviewDestination)
	finance.GET("/withdrawals", c.AdminWithdrawals)
	finance.PUT("/withdrawals/:id/decision", c.DecideWithdrawal)
	finance.GET("/top-ups", c.AdminTopUps)
	finance.PUT("/top-ups/:id/reconciliation", c.ResolveTopUp)
	finance.GET("/ledger", c.AuditEvents)
	finance.POST("/contracts/:id/partial-settlement", c.ResolvePartialWork)
}
