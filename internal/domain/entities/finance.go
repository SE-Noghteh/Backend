package entities

import "time"

type FinanceOwner struct {
	Side string
	ID   uint64
}

const (
	FinanceEmployer  = "employer"
	FinanceSeeker    = "job_seeker"
	FinanceTopUpPath = "/v1/employer/finance/top-ups"
)

type EmployerFinanceSummary struct {
	AvailableToman         int64   `json:"available_toman"`
	HeldToman              int64   `json:"held_toman"`
	HeldContractCount      int64   `json:"held_contract_count"`
	TotalFundedToman       int64   `json:"total_funded_toman"`
	ReleasedToman          int64   `json:"released_toman"`
	ReleasedContractCount  int64   `json:"released_contract_count"`
	RefundedToman          int64   `json:"refunded_toman"`
	RefundCount            int64   `json:"refund_count"`
	PendingTopUpToman      int64   `json:"pending_topup_toman"`
	PendingWithdrawalToman int64   `json:"pending_withdrawal_toman"`
	PublicationFeeToman    int64   `json:"publication_fee_toman" example:"150000"`
	TopUpPresetsToman      []int64 `json:"top_up_presets_toman"`
}

type SeekerFinanceSummary struct {
	AvailableToWithdrawToman    int64 `json:"available_to_withdraw_toman"`
	HeldForActiveContractsToman int64 `json:"held_for_active_contracts_toman"`
	PendingSettlementToman      int64 `json:"pending_settlement_toman"`
	PendingWithdrawalToman      int64 `json:"pending_withdrawal_toman"`
	EarnedTotalToman            int64 `json:"earned_total_toman"`
	WithdrawnTotalToman         int64 `json:"withdrawn_total_toman"`
}

type FinanceTopUpInput struct {
	Purpose     string `json:"purpose" binding:"required,oneof=wallet publication contract" enums:"wallet,publication,contract"`
	AmountToman int64  `json:"amount_toman,omitempty" binding:"min=0" example:"500000"`
	ContractID  uint64 `json:"contract_id,omitempty"`
}

type FinanceTopUp struct {
	ID          string     `json:"payment_id"`
	Purpose     string     `json:"purpose"`
	ContractID  *uint64    `json:"contract_id,omitempty"`
	AmountToman int64      `json:"amount_toman"`
	Status      string     `json:"status" enums:"pending,paid,failed,requires_reconciliation,refunded"`
	PaymentURL  string     `json:"payment_url,omitempty"`
	Reference   *string    `json:"reference,omitempty"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	ExpiresAt   time.Time  `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type FinanceAdminTopUp struct {
	FinanceTopUp
	EmployerID          uint64 `json:"employer_id"`
	VerifiedAmountToman *int64 `json:"verified_amount_toman,omitempty"`
}

type FinanceTopUpDecision struct {
	Action    string `json:"action" binding:"required,oneof=verify refunded"`
	Reference string `json:"reference,omitempty" binding:"max=255"`
	Reason    string `json:"reason" binding:"required,max=500"`
}

type FinanceAuditEvent struct {
	FinanceEvent
	ID            uint64 `json:"id"`
	Side          string `json:"side"`
	OwnerID       uint64 `json:"owner_id"`
	TransactionID string `json:"transaction_id"`
	Reference     string `json:"reference,omitempty"`
	Reason        string `json:"reason,omitempty"`
	RecordedBy    string `json:"recorded_by,omitempty"`
}

type FinanceFunding struct {
	ContractID         uint64 `json:"contract_id"`
	Status             string `json:"status"`
	AgreedTotalToman   int64  `json:"agreed_total_toman"`
	WalletBalanceToman int64  `json:"wallet_balance_toman"`
	ShortfallToman     int64  `json:"shortfall_toman"`
	TopUpPath          string `json:"top_up_path"`
}

type FinanceContractStatement struct {
	ContractID           uint64                `json:"contract_id"`
	Title                string                `json:"title"`
	OpportunityType      JobPostingType        `json:"opportunity_type"`
	PaymentMode          string                `json:"payment_mode"`
	ContractStatus       WorkAgreementStatus   `json:"contract_status"`
	FundingStatus        string                `json:"funding_status"`
	SettlementStatus     string                `json:"settlement_status"`
	AgreedTotalToman     int64                 `json:"agreed_total_toman"`
	FundedToman          int64                 `json:"funded_toman"`
	HeldToman            int64                 `json:"held_toman"`
	ApprovedAmountToman  int64                 `json:"approved_amount_toman"`
	ReleasedToman        int64                 `json:"released_toman"`
	RefundedToman        int64                 `json:"refunded_toman"`
	DisputedToman        int64                 `json:"disputed_toman"`
	RemainingToFundToman int64                 `json:"remaining_to_fund_toman"`
	Versions             []FinanceVersionShare `json:"versions"`
}

type FinanceVersionShare struct {
	Version      int    `json:"version"`
	Title        string `json:"title"`
	SharePercent int    `json:"share_percent"`
	AmountToman  int64  `json:"amount_toman"`
	Approved     bool   `json:"approved"`
}

type FinancePartialSettlementInput struct {
	Reason string `json:"reason" binding:"required,max=500"`
}

type FinanceDestinationInput struct {
	Number     string `json:"number" binding:"required,max=48" format:"password" extensions:"x-writeOnly"`
	HolderName string `json:"holder_name" binding:"required,max=120"`
	BankName   string `json:"bank_name,omitempty" binding:"max=100"`
	Default    bool   `json:"is_default"`
}

type FinanceDestination struct {
	ID                 uint64    `json:"id"`
	Kind               string    `json:"kind" enums:"card,iban"`
	HolderName         string    `json:"holder_name"`
	BankName           string    `json:"bank_name"`
	LastFour           string    `json:"last_four"`
	MaskedNumber       string    `json:"masked_number"`
	IsDefault          bool      `json:"is_default"`
	VerificationStatus string    `json:"verification_status" enums:"pending,verified,rejected"`
	CreatedAt          time.Time `json:"created_at"`
}

type FinanceWithdrawalInput struct {
	AmountToman   int64  `json:"amount_toman" binding:"required,gt=0"`
	DestinationID uint64 `json:"destination_id" binding:"required"`
}

type FinanceWithdrawalDecision struct {
	Status    string `json:"status" binding:"required,oneof=processing paid rejected failed reversed"`
	Reference string `json:"reference,omitempty" binding:"max=255"`
	Reason    string `json:"reason,omitempty" binding:"max=500"`
}

type FinanceDestinationDecision struct {
	Status                string `json:"status" binding:"required,oneof=verified rejected"`
	Reason                string `json:"reason" binding:"required,max=500"`
	VerificationReference string `json:"verification_reference,omitempty" binding:"max=255"`
}

type FinanceWithdrawal struct {
	ID                uint64     `json:"id"`
	AmountToman       int64      `json:"amount_toman"`
	DestinationID     uint64     `json:"destination_id"`
	MaskedDestination string     `json:"masked_destination"`
	BankName          string     `json:"bank_name"`
	Status            string     `json:"status" enums:"requested,processing,paid,rejected,failed,reversed,cancelled"`
	Reference         *string    `json:"reference,omitempty"`
	FailureReason     string     `json:"failure_reason,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	SettledAt         *time.Time `json:"settled_at,omitempty"`
}

type FinanceEvent struct {
	Kind              string    `json:"kind"`
	Status            string    `json:"status"`
	AmountToman       int64     `json:"amount_toman"`
	BalanceAfterToman *int64    `json:"balance_after_toman,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type FinanceTransaction struct {
	ID                string         `json:"id"`
	Type              string         `json:"type" enums:"top_up,withdrawal,publication_fee,escrow,release,refund"`
	Direction         string         `json:"direction" enums:"credit,debit"`
	Title             string         `json:"title"`
	Counterparty      string         `json:"counterparty,omitempty"`
	AmountToman       int64          `json:"amount_toman"`
	BalanceAfterToman *int64         `json:"balance_after_toman,omitempty"`
	Status            string         `json:"status"`
	Reference         *string        `json:"reference,omitempty"`
	ContractID        *uint64        `json:"contract_id,omitempty"`
	VersionID         *uint64        `json:"version_id,omitempty"`
	MaskedDestination string         `json:"masked_destination,omitempty"`
	FailureReason     string         `json:"failure_reason,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	SettledAt         *time.Time     `json:"settled_at,omitempty"`
	Timeline          []FinanceEvent `json:"timeline,omitempty" gorm:"-"`
}

type FinanceFilter struct {
	Type       string     `form:"type" binding:"omitempty,oneof=wallet publication_fee escrow release refund deposits withdrawals in_progress top_up withdrawal"`
	Status     string     `form:"status" binding:"max=50"`
	ContractID uint64     `form:"contract_id"`
	From       *time.Time `form:"from" time_format:"2006-01-02"`
	To         *time.Time `form:"to" time_format:"2006-01-02"`
	Limit      int        `form:"limit" binding:"min=0,max=100"`
	Offset     int        `form:"offset" binding:"min=0"`
}

type FinanceTransactionPage struct {
	Items   []FinanceTransaction `json:"items"`
	Limit   int                  `json:"limit"`
	Offset  int                  `json:"offset"`
	HasMore bool                 `json:"has_more"`
}

type FinanceAdminFilter struct {
	Side    string `form:"side" binding:"omitempty,oneof=employer job_seeker"`
	OwnerID uint64 `form:"owner_id"`
	Status  string `form:"status" binding:"max=50"`
	Limit   int    `form:"limit" binding:"min=0,max=100"`
	Offset  int    `form:"offset" binding:"min=0"`
}

type FinanceAdminWithdrawal struct {
	FinanceWithdrawal
	Side    string `json:"side"`
	OwnerID uint64 `json:"owner_id"`
}

type FinanceAdminDestination struct {
	FinanceDestination
	Side                  string  `json:"side"`
	OwnerID               uint64  `json:"owner_id"`
	VerificationReference *string `json:"verification_reference,omitempty"`
}
