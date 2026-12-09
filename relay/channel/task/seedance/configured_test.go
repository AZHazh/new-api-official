package seedance

import (
	"io"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfiguredNewModelAliasNormalizesQuotesAndBuildsRequest(t *testing.T) {
	previous := video_setting.Snapshot()
	definition := `{"protocol":"videos","billing_mode":"per_second","second_prices":{"768p":0.2},"capabilities":{"prompt":{"supported":true,"required":true,"max_length":1000},"durations":{"supported":true,"min":1,"max":15,"step":1},"resolutions":["768p"],"defaults":{"duration":5,"resolution":"768p"},"advanced_fields":[{"name":"Seed","path":"metadata.seed","widget":"number"},{"name":"Extend","path":"metadata.prompt_extend","widget":"boolean"}]}}`
	var configured video_setting.Model
	require.NoError(t, common.UnmarshalJsonStr(definition, &configured))
	next := video_setting.Catalog{Version: previous.Version + 1, Models: map[string]video_setting.Model{"custom-video-model-v1": configured}}
	raw, err := common.Marshal(next)
	require.NoError(t, err)
	require.NoError(t, video_setting.Load(string(raw)))
	t.Cleanup(func() {
		previous.Version = video_setting.Snapshot().Version + 1
		restored, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, video_setting.Load(string(restored)))
	})
	c, _ := newTaskContext(http.MethodPost, "/v1/videos", `{"model":"custom-video-model-v1","prompt":"sunrise","metadata":{"seed":0,"prompt_extend":false}}`)
	c.Set("model_mapping", `{"custom-video-model-v1":"unregistered-upstream-v9"}`)
	info := &relaycommon.RelayInfo{OriginModelName: "custom-video-model-v1", UsingGroup: "video", UserId: 1}
	a := &TaskAdaptor{}
	require.Nil(t, a.ValidateRequestAndSetAction(c, info))
	info.UpstreamModelName = "unregistered-upstream-v9"
	quote, err := a.EstimateSecondPrice(c, info, 1.5)
	require.NoError(t, err)
	assert.Equal(t, 5, quote.Seconds)
	assert.Equal(t, "768p", quote.Resolution)
	assert.Equal(t, 1.5, *quote.Amount)
	assert.False(t, quote.Approximate)
	c.Request.Header.Set("X-Video-Price-Quote", quote.QuoteToken)
	require.NoError(t, a.ValidateSecondPriceQuote(c, info))
	body, err := a.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"model":"unregistered-upstream-v9"`)
	assert.Contains(t, string(data), `"seed":0`)
	assert.Contains(t, string(data), `"prompt_extend":false`)
	for _, invalid := range []string{
		`{"model":"custom-video-model-v1","prompt":"x","seconds":"-1"}`,
		`{"model":"custom-video-model-v1","prompt":"x","seconds":"3601"}`,
		`{"model":"custom-video-model-v1","prompt":"x","seconds":"5","metadata":{"duration":10}}`,
		`{"model":"custom-video-model-v1","prompt":"x","metadata":{"resolution":"720p"}}`,
		`{"model":"custom-video-model-v1","prompt":"x","metadata":{"batch_size":2}}`,
	} {
		ctx, _ := newTaskContext(http.MethodPost, "/v1/videos", invalid)
		assert.NotNil(t, a.ValidateRequestAndSetAction(ctx, &relaycommon.RelayInfo{}), invalid)
	}
}
