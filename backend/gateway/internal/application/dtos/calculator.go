package dtos

type PriceRequest struct {
	SecurityID     string
	SettlementDate string
	Yield          string
}

type PriceResponse struct {
	CleanPrice      string `json:"clean_price"`
	AccruedInterest string `json:"accrued_interest"`
	DirtyPrice      string `json:"dirty_price"`
	MXNValue        string `json:"mxn_value"`
}

type YieldRequest struct {
	SecurityID     string
	SettlementDate string
	CleanPrice     string
}

type CashflowsRequest struct {
	SecurityID     string
	SettlementDate string
}

type CashFlow struct {
	Date   string `json:"date"`
	Amount string `json:"rate"`
}
