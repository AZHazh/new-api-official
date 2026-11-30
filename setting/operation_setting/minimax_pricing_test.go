package operation_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxSurchargeRules(t *testing.T) {
	for _, value := range []string{`[]`, `null`, `{"model":null}`, `{"model":-1}`, `{"model":"0.02"}`, `{"":1}`, `{"model":1e999}`} {
		assert.Error(t, ValidateMiniMaxPricesJSON(value), value)
	}
	value := `{"*":0.02,"local-model":0.03,"local-model@1080P":0}`
	require.NoError(t, ValidateMiniMaxPricesJSON(value))
	common.OptionMapRWMutex.Lock()
	previous, existed := common.OptionMap[MiniMaxPriceOptionKey]
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[MiniMaxPriceOptionKey] = value
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[MiniMaxPriceOptionKey] = previous
		} else {
			delete(common.OptionMap, MiniMaxPriceOptionKey)
		}
	})
	for _, tc := range []struct {
		model, resolution string
		want              float64
	}{
		{"local-model", "1080P", 0}, {"local-model", "768P", 0.03}, {"other", "1080P", 0.02},
	} {
		rate, err := MiniMaxExtraPerSecondCNY(tc.model, tc.resolution)
		require.NoError(t, err)
		assert.Equal(t, tc.want, rate)
	}
}
