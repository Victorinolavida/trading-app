package calculateyield

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Command struct {
	SecurityID     uuid.UUID
	SettlementDate time.Time
	CleanPrice     decimal.Decimal
}

type Result struct {
	Yield string
}
