package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type FinanceRepository interface {
	EmployerSummary(context.Context, uint64) (*entities.EmployerFinanceSummary, error)
	SeekerSummary(context.Context, uint64) (*entities.SeekerFinanceSummary, error)
	Transactions(context.Context, entities.FinanceOwner, entities.FinanceFilter, bool) (*entities.FinanceTransactionPage, error)
	Transaction(context.Context, entities.FinanceOwner, string, bool) (*entities.FinanceTransaction, error)
	CreditTopUp(context.Context, uint64, string, entities.FinanceTopUpInput) (*entities.FinanceTopUp, error)
	TopUp(context.Context, uint64, string) (*entities.FinanceTopUp, error)
	FundContract(context.Context, uint64, uint64) (*entities.FinanceFunding, error)
	ContractStatement(context.Context, entities.FinanceOwner, uint64) (*entities.FinanceContractStatement, error)
	SettlePartialWork(context.Context, uint64, string, string) (*entities.FinanceContractStatement, error)
	Destinations(context.Context, entities.FinanceOwner) ([]entities.FinanceDestination, error)
	AddDestination(context.Context, entities.FinanceOwner, entities.FinanceDestination, bool) (*entities.FinanceDestination, error)
	DefaultDestination(context.Context, entities.FinanceOwner, uint64) (*entities.FinanceDestination, error)
	DeleteDestination(context.Context, entities.FinanceOwner, uint64) error
	Withdraw(context.Context, entities.FinanceOwner, string, entities.FinanceWithdrawalInput) (*entities.FinanceWithdrawal, error)
	Withdrawal(context.Context, entities.FinanceOwner, uint64) (*entities.FinanceWithdrawal, error)
	Withdrawals(context.Context, entities.FinanceOwner, int, int) ([]entities.FinanceWithdrawal, error)
	CancelWithdrawal(context.Context, entities.FinanceOwner, uint64) (*entities.FinanceWithdrawal, error)
	AdminDestinations(context.Context, entities.FinanceAdminFilter) ([]entities.FinanceAdminDestination, error)
	ReviewDestination(context.Context, uint64, string, entities.FinanceDestinationDecision) (*entities.FinanceAdminDestination, error)
	AdminWithdrawals(context.Context, entities.FinanceAdminFilter) ([]entities.FinanceAdminWithdrawal, error)
	DecideWithdrawal(context.Context, uint64, string, entities.FinanceWithdrawalDecision) (*entities.FinanceAdminWithdrawal, error)
	AdminTopUps(context.Context, entities.FinanceAdminFilter) ([]entities.FinanceAdminTopUp, error)
	AuditEvents(context.Context, entities.FinanceAdminFilter) ([]entities.FinanceAuditEvent, error)
}
