package domainerrors

import "errors"

var (
	ErrInvalidPassport        = errors.New("invalid skill passport input")
	ErrPortfolioNotFound      = errors.New("portfolio item not found")
	ErrPortfolioProjectExists = errors.New("project already in portfolio")
)
