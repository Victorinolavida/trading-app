package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// The reference data has no coupon terms yet, so every bond uses these.
const (
	couponPeriodDays = 182
	dayCountBasis    = 360
)

// defaultCouponRate applies to the bonds whose name does not state a rate.
var defaultCouponRate = decimal.New(5, -2)

// Bond holds the terms that determine the cash flows of a security.
type Bond struct {
	publicID     uuid.UUID
	maturityDate time.Time
	nominalValue Decimal
	couponRate   decimal.Decimal
	udiLinked    bool
}

func (b Bond) PublicID() uuid.UUID         { return b.publicID }
func (b Bond) MaturityDate() time.Time     { return b.maturityDate }
func (b Bond) NominalValue() Decimal       { return b.nominalValue }
func (b Bond) CouponRate() decimal.Decimal { return b.couponRate }

// IsUDILinked reports whether the bond is priced in UDIs instead of pesos.
func (b Bond) IsUDILinked() bool { return b.udiLinked }

// NewBond derives the terms of a bond from its reference data. The coupon rate
// comes from the name, e.g. 8% for "MBONO 8 02/21/36 M".
func NewBond(publicID uuid.UUID, name, securityType, currency string, maturityDate time.Time, nominalValue Decimal) *Bond {
	return &Bond{
		publicID:     publicID,
		maturityDate: maturityDate,
		nominalValue: nominalValue,
		couponRate:   couponRateFromName(name),
		udiLinked:    isUDILinked(securityType, currency),
	}
}

// Schedule returns the payments that a buyer receives after the settlement date.
func (b Bond) Schedule(settlement time.Time) (*CouponSchedule, error) {
	return BuildCouponSchedule(b.maturityDate, settlement, couponPeriodDays, dayCountBasis, b.couponRate, b.nominalValue)
}

func isUDILinked(securityType, currency string) bool {
	if strings.EqualFold(strings.TrimSpace(currency), "UDI") {
		return true
	}
	switch strings.ToUpper(strings.TrimSpace(securityType)) {
	case "UDI", "UDIBONO", "UD":
		return true
	default:
		return false
	}
}

func couponRateFromName(name string) decimal.Decimal {
	for _, field := range strings.Fields(name) {
		if rate, err := decimal.NewFromString(strings.TrimSuffix(field, "%")); err == nil && !rate.IsNegative() {
			return rate.Shift(-2)
		}
	}
	return defaultCouponRate
}
