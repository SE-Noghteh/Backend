package domainerrors

import "errors"

var (
	ErrWorkChatClosed          = errors.New("work agreement chat is closed")
	ErrWorkChatMessageConflict = errors.New("client message ID already used")

	ErrAgreementNotFound      = errors.New("agreement not found")
	ErrAgreementConflict      = errors.New("agreement cannot transition")
	ErrAgreementStartDate     = errors.New("work posting needs a valid future start date")
	ErrWorkPaymentUnavailable = errors.New("work payment gateway unavailable")
)
