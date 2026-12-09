package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoPricingSyncPreservesCapabilitiesAndRejectsInvalidPrices(t *testing.T) {
	definition := `{"protocol":"videos","billing_mode":"per_second","second_prices":{"768p":0.2},"capabilities":{"prompt":{"supported":true},"resolutions":["768p"],"durations":{"supported":true,"values":[5]},"defaults":{"duration":5,"resolution":"768p"}}}`
	var object map[string]any
	require.NoError(t, common.UnmarshalJsonStr(definition, &object))
	normalized := normalizeSyncValue("video_models", definition)
	require.IsType(t, "", normalized)
	assert.Equal(t, normalized, normalizeSyncValue("video_models", object))
	assert.Contains(t, normalized, `"second_prices":{"768p":0.2}`)
	object["second_prices"] = map[string]float64{}
	assert.Nil(t, normalizeSyncValue("video_models", object))
	object["billing_mode"] = ""
	assert.Nil(t, normalizeSyncValue("video_models", object))
	assert.Equal(t, 2.0, normalizeSyncValue("model_price", 2.0))
}
