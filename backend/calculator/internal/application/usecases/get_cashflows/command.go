package getcashflows

import (
	"time"

	"github.com/google/uuid"
)

type Command struct {
	SecurityID uuid.UUID
	// SettlementDate defaults to today.
	SettlementDate time.Time
}

type CashFlow struct {
	Date   time.Time
	Amount string
}

type Result struct {
	CashFlows []CashFlow
}
