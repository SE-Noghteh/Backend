package ports

import (
	"context"
	"time"
)

type VerifiedWorkPayment struct {
	Status      string    `json:"status"`
	Reference   string    `json:"reference"`
	AmountToman int64     `json:"amount_toman"`
	PaidAt      time.Time `json:"paid_at"`
}

type WorkPaymentGateway interface {
	SimulationEnabled() bool
	Create(ctx context.Context, paymentID string, amountToman int64, expiresAt time.Time) (string, error)
	Verify(ctx context.Context, paymentID string) (VerifiedWorkPayment, error)
}
