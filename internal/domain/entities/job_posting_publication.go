package entities

import "time"

const JobPostingPublicationFeeToman int64 = 150_000

type JobPostingPublicationQuote struct {
	TopUpPath          string `json:"top_up_path" example:"/v1/employer/finance/top-ups"`
	ShortfallToman     int64  `json:"shortfall_toman" example:"0"`
	FeeToman           int64  `json:"fee_toman" example:"150000"`
	WalletBalanceToman int64  `json:"wallet_balance_toman" example:"4200000"`
	BalanceAfterToman  *int64 `json:"balance_after_toman" example:"4050000"`
	CanPay             bool   `json:"can_pay" example:"true"`
}

type JobPostingPublication struct {
	ID                uint64    `json:"id" example:"42"`
	Status            string    `json:"status" example:"published"`
	FeeToman          int64     `json:"fee_toman" example:"150000"`
	BalanceAfterToman int64     `json:"balance_after_toman" example:"4050000"`
	PublishedAt       time.Time `json:"published_at"`
}
