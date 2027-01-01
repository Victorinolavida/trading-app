package domain

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/victorinolavida/calculator/internal/domainerrors"
)

// Decimal is an amount with six decimals, stored as a scaled integer.
type Decimal int64

const (
	DecimalScale    int64 = 1_000_000
	MaxDecimalValue int64 = 1_000_000_000 * DecimalScale
)

// ParseDecimal reads a decimal string and drops the digits after the sixth decimal.
func ParseDecimal(value string) (Decimal, error) {
	d, err := decimal.NewFromString(value)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", domainerrors.ErrInvalidNumericNumber, value)
	}
	scaled := d.Shift(6).Truncate(0)
	if scaled.IsNegative() || scaled.GreaterThan(decimal.NewFromInt(MaxDecimalValue)) {
		return 0, domainerrors.ErrInvalidNumericNumber
	}
	return Decimal(scaled.IntPart()), nil
}

func (d Decimal) String() string {
	v := int64(d)
	neg := v < 0
	if neg {
		v = -v
	}
	whole, frac := v/int64(DecimalScale), v%int64(DecimalScale)
	s := fmt.Sprintf("%d", whole)
	if frac != 0 {
		s += "." + strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	}
	if neg {
		return "-" + s
	}
	return s
}
