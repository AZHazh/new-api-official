package common

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskPriceConvertsCurrencyAndAddsPerSecondSurcharge(t *testing.T) {
	price := &TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 500000, GroupRatio: 1.5, Seconds: 10, ExtraPerSecondCNY: 0.02}
	for _, currency := range []string{"CNY", "RMB", "¥", "￥", "USD", "$"} {
		t.Run(currency, func(t *testing.T) {
			amount := 7.0
			if currency == "USD" || currency == "$" {
				amount = 1
			}
			usd, quota, clamp, err := price.Calculate(&TaskUsage{Amount: &amount, Currency: currency})
			require.NoError(t, err)
			assert.Nil(t, clamp)
			assert.InDelta(t, 7.2/7*1.5, usd, 1e-12)
			assert.Equal(t, 771429, quota)
		})
	}
}

func TestTaskPriceRejectsMissingInvalidAndOverflowingAmounts(t *testing.T) {
	price := &TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 500000, GroupRatio: 1, Seconds: 5}
	_, _, _, err := price.Calculate(nil)
	require.Error(t, err)
	_, _, _, err = price.Calculate(&TaskUsage{Currency: "USD"})
	require.Error(t, err)
	for _, amount := range []float64{-1, math.NaN(), math.Inf(1), math.MaxFloat64} {
		_, quota, _, err := price.Calculate(&TaskUsage{Amount: &amount, Currency: "USD"})
		assert.Error(t, err)
		assert.GreaterOrEqual(t, quota, 0)
	}
	zero := 0.0
	_, quota, _, err := price.Calculate(&TaskUsage{Amount: &zero, Currency: "USD"})
	require.NoError(t, err)
	assert.Zero(t, quota)
	_, _, _, err = price.Calculate(&TaskUsage{Amount: &zero, Currency: "EUR"})
	assert.Error(t, err)
	price.Seconds = MaxTaskDurationSeconds + 1
	_, _, _, err = price.Calculate(&TaskUsage{Amount: &zero, Currency: "USD"})
	assert.Error(t, err)
}
