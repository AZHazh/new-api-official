package video_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoConfigurationValidatesCompleteContract(t *testing.T) {
	const valid = `{"protocol":"videos","billing_mode":"per_second","second_prices":{"768p":0.2},"capabilities":{"prompt":{"supported":true,"required":true,"max_length":1000},"durations":{"supported":true,"min":1,"max":15,"step":1},"resolutions":["768p"],"defaults":{"duration":5,"resolution":"768p"}}}`
	cases := []struct {
		name   string
		change func(*Model)
	}{
		{"missing price", func(m *Model) { delete(m.SecondPrices, "768p") }},
		{"negative price", func(m *Model) { m.SecondPrices["768p"] = -1 }},
		{"unknown resolution price", func(m *Model) { m.SecondPrices["720p"] = 1 }},
		{"invalid default duration", func(m *Model) { *m.Capabilities.Defaults.Duration = 0 }},
		{"duration upper bound", func(m *Model) { m.Capabilities.Durations.Values = []int{5, 3601} }},
		{"automatic duration", func(m *Model) { n := -1; m.Capabilities.Durations.SmartValue = &n }},
		{"invalid resolution default", func(m *Model) { m.Capabilities.Defaults.Resolution = "720p" }},
		{"native batch", func(m *Model) { m.Capabilities.BatchSizes = []int{1, 2} }},
		{"native incompatible media", func(m *Model) {
			m.Protocol = ProtocolMiniMax
			m.Capabilities.Media = []MediaCapability{{Type: "audio", Field: "metadata.audio_url", MaxItems: 1}}
		}},
		{"scalar field as number", func(m *Model) {
			m.Capabilities.AdvancedFields = []AdvancedField{{Name: "Audio", Path: "metadata.generate_audio", Widget: "number"}}
		}},
		{"invalid field default", func(m *Model) {
			m.Capabilities.AdvancedFields = []AdvancedField{{Name: "Seed", Path: "metadata.seed", Widget: "number", DefaultValue: "0"}}
		}},
	}
	var base Model
	require.NoError(t, common.UnmarshalJsonStr(valid, &base))
	require.NoError(t, ValidateModel(base, 3600))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var definition Model
			require.NoError(t, common.UnmarshalJsonStr(valid, &definition))
			tc.change(&definition)
			assert.Error(t, ValidateModel(definition, 3600))
		})
	}
}
