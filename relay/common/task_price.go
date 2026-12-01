package common

import (
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// TaskUsage is private provider accounting data, never a client-supplied price.
type TaskUsage struct {
	Amount   *float64 `json:"amount"`
	Currency string   `json:"currency"`
}

// TaskPriceSnapshot freezes currency conversion and site pricing at submission.
// FinalQuota is a pointer because a successful task can legitimately cost zero.
type TaskPriceSnapshot struct {
	USDToCNY    float64 `json:"usd_to_cny"`
	QuotaPerUSD float64 `json:"quota_per_usd"`
	// Older tasks omit this flag and retain their original billing contract.
	ApplyExchangeRate bool       `json:"apply_exchange_rate,omitempty"`
	GroupRatio        float64    `json:"group_ratio"`
	Seconds           int        `json:"seconds"`
	ExtraPerSecondCNY float64    `json:"extra_per_second_cny"`
	FinalUsage        *TaskUsage `json:"final_usage,omitempty"`
	FinalQuota        *int       `json:"final_quota,omitempty"`
}

func (p *TaskPriceSnapshot) Calculate(usage *TaskUsage) (float64, int, *common.QuotaClamp, error) {
	if p == nil || usage == nil || usage.Amount == nil {
		return 0, 0, nil, fmt.Errorf("upstream price is not available")
	}
	for _, value := range []float64{p.USDToCNY, p.QuotaPerUSD} {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, 0, nil, fmt.Errorf("invalid task currency conversion")
		}
	}
	for _, value := range []float64{*usage.Amount, p.GroupRatio, p.ExtraPerSecondCNY} {
		if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, 0, nil, fmt.Errorf("invalid task price")
		}
	}
	if p.Seconds <= 0 || p.Seconds > MaxTaskDurationSeconds {
		return 0, 0, nil, fmt.Errorf("invalid task pricing duration")
	}
	amountUSD := *usage.Amount
	switch strings.ToUpper(strings.TrimSpace(usage.Currency)) {
	case "USD", "$":
	case "CNY", "RMB", "¥", "￥":
		amountUSD /= p.USDToCNY
	default:
		return 0, 0, nil, fmt.Errorf("unsupported upstream currency")
	}
	priceUSD := (amountUSD + float64(p.Seconds)*p.ExtraPerSecondCNY/p.USDToCNY) * p.GroupRatio
	if p.ApplyExchangeRate {
		priceUSD *= p.USDToCNY
	}
	quota, clamp := common.QuotaRoundChecked(priceUSD * p.QuotaPerUSD)
	if clamp != nil {
		return 0, quota, clamp, fmt.Errorf("task price exceeds the supported quota range")
	}
	return priceUSD, quota, nil, nil
}
