package models

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type FinanceTopUpRow struct {
	entities.FinanceTopUp
	EmployerID          uint64 `gorm:"not null;uniqueIndex:finance_top_up_key,priority:1"`
	IdempotencyKey      string `gorm:"size:128;not null;uniqueIndex:finance_top_up_key,priority:2"`
	VerifiedAmountToman *int64
	GatewayReference    *string `gorm:"size:255;uniqueIndex"`
}

func (FinanceTopUpRow) TableName() string { return "finance_top_ups" }

type FinanceDestinationRow struct {
	entities.FinanceDestination
	VerificationReference *string `gorm:"size:255;uniqueIndex"`
	Side                  string  `gorm:"size:12;not null;index:finance_destination_owner,priority:1;uniqueIndex:finance_default_destination,where:is_default AND deleted_at IS NULL,priority:1"`
	OwnerID               uint64  `gorm:"not null;index:finance_destination_owner,priority:2;uniqueIndex:finance_default_destination,where:is_default AND deleted_at IS NULL,priority:2"`
	DeletedAt             *time.Time
	ReviewedAt            *time.Time
	ReviewedBy            string
	ReviewReason          string
}

func (FinanceDestinationRow) TableName() string { return "finance_destinations" }

type FinanceWithdrawalRow struct {
	entities.FinanceWithdrawal
	Side           string  `gorm:"size:12;not null;uniqueIndex:finance_withdrawal_key,priority:1"`
	OwnerID        uint64  `gorm:"not null;uniqueIndex:finance_withdrawal_key,priority:2"`
	IdempotencyKey string  `gorm:"size:128;not null;uniqueIndex:finance_withdrawal_key,priority:3"`
	BankReference  *string `gorm:"size:255;uniqueIndex"`
}

func (FinanceWithdrawalRow) TableName() string { return "finance_withdrawals" }

type FinanceLedgerRow struct {
	ID                uint64 `gorm:"primaryKey"`
	Side              string `gorm:"size:12;not null;uniqueIndex:finance_event,priority:1"`
	OwnerID           uint64 `gorm:"not null;uniqueIndex:finance_event,priority:2"`
	TransactionID     string `gorm:"size:272;not null;uniqueIndex:finance_event,priority:3"`
	Kind              string `gorm:"size:32;not null;uniqueIndex:finance_event,priority:4"`
	Status            string
	AmountToman       int64
	BalanceAfterToman *int64
	RecordedBy        string
	Reference         string `gorm:"size:255"`
	Reason            string `gorm:"size:500"`
	CreatedAt         time.Time
}

func (FinanceLedgerRow) TableName() string { return "finance_ledger" }
