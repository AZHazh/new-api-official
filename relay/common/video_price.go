package common

import (
	"fmt"
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

// VideoPriceSnapshot is the site's immutable selling-price contract. Upstream
// usage and the playback duration never change this fixed-duration charge.
type VideoPriceSnapshot struct {
	UnitPriceUSD      float64 `json:"unit_price_usd"`
	Seconds           int     `json:"seconds"`
	Resolution        string  `json:"resolution"`
	GroupRatio        float64 `json:"group_ratio"`
	QuotaPerUSD       float64 `json:"quota_per_usd"`
	ConfigVersion     int64   `json:"config_version"`
	MaxOverdraftQuota int     `json:"max_overdraft_quota"`
}

func (price VideoPriceSnapshot) Calculate() (float64, int, *common.QuotaClamp, error) {
	if price.Seconds <= 0 || price.Seconds > MaxTaskDurationSeconds || price.Resolution == "" {
		return 0, 0, nil, fmt.Errorf("invalid video billing parameters")
	}
	for _, value := range []float64{price.UnitPriceUSD, price.QuotaPerUSD} {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, 0, nil, fmt.Errorf("invalid video price or conversion ratio")
		}
	}
	if price.GroupRatio < 0 || math.IsNaN(price.GroupRatio) || math.IsInf(price.GroupRatio, 0) {
		return 0, 0, nil, fmt.Errorf("invalid video group ratio")
	}
	amount := decimal.NewFromFloat(price.UnitPriceUSD).Mul(decimal.NewFromInt(int64(price.Seconds))).Mul(decimal.NewFromFloat(price.GroupRatio))
	quota, clamp := common.QuotaFromDecimalChecked(amount.Mul(decimal.NewFromFloat(price.QuotaPerUSD)))
	if quota <= 0 && clamp == nil && price.GroupRatio != 0 {
		return 0, 0, nil, fmt.Errorf("video price is below the minimum billable quota")
	}
	return decimal.NewFromInt(int64(quota)).Div(decimal.NewFromFloat(price.QuotaPerUSD)).InexactFloat64(), quota, clamp, nil
}
