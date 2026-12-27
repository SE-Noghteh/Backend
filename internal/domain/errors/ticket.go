package domainerrors

import "errors"

var (
	ErrInvalidTicket   = errors.New("invalid ticket")
	ErrTicketReference = errors.New("ticket reference is unavailable")
	ErrTicketNotFound  = errors.New("ticket not found")
	ErrTicketClosed    = errors.New("ticket is closed")
)
