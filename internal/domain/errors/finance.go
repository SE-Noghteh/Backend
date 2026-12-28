package domainerrors

import "errors"

var (
	ErrFinanceAccountNotEmpty       = errors.New("account has a finance balance or pending finance operations")
	ErrInvalidFinanceInput          = errors.New("invalid finance request")
	ErrFinanceNotFound              = errors.New("finance record not found")
	ErrFinanceConflict              = errors.New("finance operation conflicts with current state")
	ErrFinanceDestinationUnverified = errors.New("withdrawal requires a verified destination")
	ErrFinanceIdentityRequired      = errors.New("withdrawal requires an approved identity")
)
