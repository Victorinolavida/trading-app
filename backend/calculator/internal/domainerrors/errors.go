package domainerrors

import (
	"errors"
	"slices"
)

var (
	ErrInvalidSecurityID     = errors.New("invalid security_id")
	ErrInvalidSettlementDate = errors.New("invalid settlement_date")
	ErrInvalidYield          = errors.New("invalid yield")
	ErrInvalidCleanPrice     = errors.New("invalid clean_price")

	ErrInvalidNumericNumber    = errors.New("invalid numeric value")
	ErrInvalidScheduleInputs   = errors.New("invalid coupon schedule inputs")
	ErrMissingDates            = errors.New("maturity and settlement dates are required")
	ErrSettlementAfterMaturity = errors.New("settlement date is after maturity")
	ErrYieldTooLow             = errors.New("yield implies a nonpositive discount factor")
	ErrPriceNotPositive        = errors.New("clean price must be positive")
	ErrYieldAtMaturity         = errors.New("yield is undefined at maturity")
	ErrYieldNotBracketed       = errors.New("could not bracket yield for the clean price")
	ErrYieldNotConverged       = errors.New("yield calculation did not converge")

	ErrSecurityNotFound = errors.New("security not found")
	ErrUDIQuoteNotFound = errors.New("no UDI quote for the settlement date")
)

var notComputable = []error{
	ErrInvalidSecurityID,
	ErrInvalidSettlementDate,
	ErrInvalidYield,
	ErrInvalidCleanPrice,
	ErrInvalidNumericNumber,
	ErrInvalidScheduleInputs,
	ErrMissingDates,
	ErrSettlementAfterMaturity,
	ErrYieldTooLow,
	ErrPriceNotPositive,
	ErrYieldAtMaturity,
	ErrYieldNotBracketed,
	ErrYieldNotConverged,
	ErrSecurityNotFound,
	ErrUDIQuoteNotFound,
}

// IsNotComputable reports whether the calculation has no result for the given
// input, as opposed to a failure of the service.
func IsNotComputable(err error) bool {
	return slices.ContainsFunc(notComputable, func(target error) bool { return errors.Is(err, target) })
}
