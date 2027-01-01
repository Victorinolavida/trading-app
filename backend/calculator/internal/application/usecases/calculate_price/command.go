package calculateprice

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Command struct {
	SecurityID     uuid.UUID
	SettlementDate time.Time
	Yield          decimal.Decimal
}

type Result struct {
	CleanPrice      string
	AccruedInterest string
	DirtyPrice      string
	// MXNValue is the clean price in pesos. Empty when a UDI bond has no quote
	// for the settlement date.
	MXNValue string
}
