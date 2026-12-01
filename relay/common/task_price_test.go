package common

import (
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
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

func TestTaskPriceAppliesFrozenExchangeRateToVideoAmountAndQuota(t *testing.T) {
	price := &TaskPriceSnapshot{USDToCNY: 7.3, QuotaPerUSD: 500000, ApplyExchangeRate: true, GroupRatio: 1, Seconds: 5}
	for _, usage := range []struct {
		amount   float64
		currency string
	}{
		{amount: 2.863874, currency: "CNY"},
		{amount: 0.3923115068493151, currency: "USD"},
	} {
		t.Run(usage.currency, func(t *testing.T) {
			amount, quota, clamp, err := price.Calculate(&TaskUsage{Amount: &usage.amount, Currency: usage.currency})
			require.NoError(t, err)
			assert.Nil(t, clamp)
			assert.InDelta(t, 2.863874, amount, 1e-12)
			assert.Equal(t, 1431937, quota)
		})
	}
}

func TestTaskPricePersistedSnapshotsPreserveTheirBillingContract(t *testing.T) {
	for _, test := range []struct {
		name     string
		snapshot string
		quota    int
	}{
		{
			name:     "legacy task retains USD quota conversion",
			snapshot: `{"usd_to_cny":7.3,"quota_per_usd":500000,"group_ratio":1,"seconds":5}`,
			quota:    196156,
		},
		{
			name:     "new video task restores the exchange rate adjustment",
			snapshot: `{"usd_to_cny":7.3,"quota_per_usd":500000,"apply_exchange_rate":true,"group_ratio":1,"seconds":5}`,
			quota:    1431937,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var price TaskPriceSnapshot
			require.NoError(t, common.UnmarshalJsonStr(test.snapshot, &price))
			amount := 2.863874
			_, quota, clamp, err := price.Calculate(&TaskUsage{Amount: &amount, Currency: "CNY"})
			require.NoError(t, err)
			assert.Nil(t, clamp)
			assert.Equal(t, test.quota, quota)
		})
	}
}

func TestTaskPriceRejectsExchangeRateAdjustedQuotaOverflow(t *testing.T) {
	price := &TaskPriceSnapshot{USDToCNY: 7.3, QuotaPerUSD: 500000, ApplyExchangeRate: true, GroupRatio: 1, Seconds: 5}
	amount := 1000.0
	_, quota, clamp, err := price.Calculate(&TaskUsage{Amount: &amount, Currency: "USD"})
	require.Error(t, err)
	require.NotNil(t, clamp)
	assert.Equal(t, common.MaxQuota, quota)
	assert.Equal(t, common.QuotaClampOverflow, clamp.Kind)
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
