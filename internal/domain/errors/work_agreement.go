package domainerrors

import "errors"

var (
	ErrAgreementNotFound      = errors.New("agreement not found")
	ErrAgreementConflict      = errors.New("agreement cannot transition")
	ErrAgreementStartDate     = errors.New("work posting needs a valid future start date")
	ErrWorkPaymentUnavailable = errors.New("work payment gateway unavailable")
)
