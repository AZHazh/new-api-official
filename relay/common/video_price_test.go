package common

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoPriceUsesRequestedSecondsAndQuotaPrecision(t *testing.T) {
	price := VideoPriceSnapshot{UnitPriceUSD: 0.1234567, Seconds: 5, Resolution: "768p", GroupRatio: 1.5, QuotaPerUSD: 500000, ConfigVersion: 3}
	amount, quota, clamp, err := price.Calculate()
	require.NoError(t, err)
	require.Nil(t, clamp)
	assert.Equal(t, 462963, quota)
	assert.Equal(t, float64(quota)/500000, amount, "estimate must equal the actual reserved amount")
	for _, invalid := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		price.UnitPriceUSD = invalid
		_, _, _, err = price.Calculate()
		require.Error(t, err)
	}
}

func TestVideoPriceRejectsInvalidDurationAndAuditsOverflow(t *testing.T) {
	price := VideoPriceSnapshot{UnitPriceUSD: 1, Seconds: 5, Resolution: "720p", GroupRatio: 1, QuotaPerUSD: 500000}
	for _, seconds := range []int{-1, 0, MaxTaskDurationSeconds + 1} {
		price.Seconds = seconds
		_, _, _, err := price.Calculate()
		require.Error(t, err)
	}
	price.Seconds, price.UnitPriceUSD = 5, math.MaxFloat64
	_, quota, clamp, err := price.Calculate()
	require.NoError(t, err)
	require.NotNil(t, clamp)
	assert.Positive(t, quota, "overflow must never turn a charge into a credit")
}

func TestVideoPricePreservesFreeGroupWithoutAllowingNegativeRatios(t *testing.T) {
	price := VideoPriceSnapshot{UnitPriceUSD: 0.2, Seconds: 5, Resolution: "768p", GroupRatio: 0, QuotaPerUSD: 500000}
	amount, quota, clamp, err := price.Calculate()
	require.NoError(t, err)
	require.Nil(t, clamp)
	assert.Zero(t, amount)
	assert.Zero(t, quota)
	for _, ratio := range []float64{-1, math.NaN(), math.Inf(1)} {
		price.GroupRatio = ratio
		_, _, _, err := price.Calculate()
		require.Error(t, err)
	}
}
