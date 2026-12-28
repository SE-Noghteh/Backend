package domainerrors

import "errors"

var (
	ErrInternshipCapacity      = errors.New("internship capacity is full or below the number of reserved places")
	ErrWorkChatClosed          = errors.New("work agreement chat is closed")
	ErrWorkChatMessageConflict = errors.New("client message ID already used")

	ErrAgreementNotFound      = errors.New("agreement not found")
	ErrAgreementConflict      = errors.New("agreement cannot transition")
	ErrAgreementStartDate     = errors.New("work posting needs a valid future start date")
	ErrWorkPaymentUnavailable = errors.New("work payment gateway unavailable")
)
