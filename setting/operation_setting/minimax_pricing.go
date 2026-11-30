package operation_setting

import (
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const MiniMaxPriceOptionKey = "minimax_pricing.extra_per_second_cny"

var miniMaxPricing = struct {
	ExtraPerSecondCNY string `json:"extra_per_second_cny"`
}{ExtraPerSecondCNY: "{}"}

func init() {
	config.GlobalConfig.Register("minimax_pricing", &miniMaxPricing)
}

// Rules use public model names, optionally followed by @resolution. The most
// specific entry wins; an explicit zero overrides the global surcharge.
func ValidateMiniMaxPricesJSON(value string) error {
	var rules map[string]*float64
	if err := common.UnmarshalJsonStr(value, &rules); err != nil || rules == nil {
		return fmt.Errorf("MiniMax pricing must be a JSON object of CNY surcharges per second")
	}
	for key, rate := range rules {
		if strings.TrimSpace(key) != key || key == "" || rate == nil || *rate < 0 || math.IsNaN(*rate) || math.IsInf(*rate, 0) {
			return fmt.Errorf("invalid MiniMax surcharge for %q", key)
		}
	}
	return nil
}

func MiniMaxExtraPerSecondCNY(modelName, resolution string) (float64, error) {
	common.OptionMapRWMutex.RLock()
	value := common.OptionMap[MiniMaxPriceOptionKey]
	common.OptionMapRWMutex.RUnlock()
	if value == "" {
		value = "{}"
	}
	if err := ValidateMiniMaxPricesJSON(value); err != nil {
		return 0, err
	}
	var rules map[string]float64
	_ = common.UnmarshalJsonStr(value, &rules)
	for _, key := range []string{modelName + "@" + resolution, modelName, "*"} {
		if rate, ok := rules[key]; ok {
			return rate, nil
		}
	}
	return 0, nil
}
