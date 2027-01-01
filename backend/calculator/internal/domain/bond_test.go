package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewBondDerivesTerms(t *testing.T) {
	maturity := time.Date(2036, 2, 21, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, securityType, currency string
		rate                         string
		udi                          bool
	}{
		{"MBONO 8 02/21/36 M", "M", "MXN", "0.08", false},
		{"Mexico 7.25% 30-Jun-2035", "M", "MXN", "0.0725", false},
		{"MBONO 03/04/40", "M", "MXN", "0.05", false}, // no rate in the name
		{"UDI 4.5 11/22/35 S", "S", "UDI", "0.045", true},
		{"UDI 4 10/29/54", " udibono ", "MXN", "0.04", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bond := NewBond(uuid.New(), tc.name, tc.securityType, tc.currency, maturity, Decimal(100*DecimalScale))
			require.Equal(t, tc.rate, bond.CouponRate().String())
			require.Equal(t, tc.udi, bond.IsUDILinked())
			schedule, err := bond.Schedule(maturity.AddDate(0, 0, -200))
			require.NoError(t, err)
			require.Len(t, schedule.CashFlows, 2)
		})
	}
}

func TestParseDecimal(t *testing.T) {
	d, err := ParseDecimal("100.1234567")
	require.NoError(t, err)
	require.Equal(t, "100.123456", d.String())
	for _, value := range []string{"", "abc", "-1", "1000000001"} {
		_, err := ParseDecimal(value)
		require.Error(t, err, value)
	}
}
