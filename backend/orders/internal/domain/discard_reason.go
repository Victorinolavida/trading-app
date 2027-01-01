package domain

// DiscardReason tells the trader why the engine killed an incoming order.
// Values are part of the notification payload read by the frontend.
type DiscardReason string

const (
	DiscardNone                  DiscardReason = ""
	DiscardInternalCrossing      DiscardReason = "internal_crossing"
	DiscardInsufficientLiquidity DiscardReason = "insufficient_liquidity"
)

func (r DiscardReason) String() string { return string(r) }
