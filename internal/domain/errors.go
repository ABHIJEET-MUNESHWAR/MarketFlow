package domain

import "errors"

// Domain validation and state-machine errors.
var (
	ErrEmptyID           = errors.New("domain: id required")
	ErrEmptyAccount      = errors.New("domain: account required")
	ErrInvalidSymbol     = errors.New("domain: invalid symbol")
	ErrInvalidSide       = errors.New("domain: invalid side")
	ErrInvalidQuantity   = errors.New("domain: quantity must be positive")
	ErrInvalidPrice      = errors.New("domain: price must be positive")
	ErrInvalidDate       = errors.New("domain: settlement date must be YYYY-MM-DD")
	ErrInvalidTransition = errors.New("domain: illegal instruction status transition")
)
