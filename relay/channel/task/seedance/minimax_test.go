package seedance

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxDocumentedMediaCombinations(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"OW text", `{"model":"minimax-h3-ow-i2v","prompt":"move","seconds":"10","metadata":{"resolution":"1080P"}}`, true},
		{"OW three media types", `{"model":"minimax-h3-ow-t2v","prompt":"move","images":["https://cdn.example/a.png"],"metadata":{"video_urls":["https://cdn.example/a.mp4"],"audio_urls":["https://cdn.example/a.mp3"]}}`, true},
		{"OW obsolete resolution", `{"model":"minimax-h3-ow-t2v","prompt":"move","metadata":{"resolution":"720p"}}`, false},
		{"fast one video", `{"model":"minimax-h3-ow-r2v-fast","prompt":"move","metadata":{"video_urls":["https://cdn.example/a.mp4"]}}`, true},
		{"fast two videos", `{"model":"minimax-h3-ow-r2v-fast","prompt":"move","metadata":{"video_urls":["https://cdn.example/a.mp4","https://cdn.example/b.mp4"]}}`, false},
		{"audio drive", `{"model":"minimax-h3-ow-ref2va-audio-drive-fast","prompt":"sing","images":["https://cdn.example/a.png"],"metadata":{"audio_url":"https://cdn.example/a.mp3","resolution":"720p"}}`, true},
		{"audio drive missing audio", `{"model":"minimax-h3-ow-ref2va-audio-drive-fast","prompt":"sing","images":["https://cdn.example/a.png"]}`, false},
		{"H3 text rejects image", `{"model":"hailuo-h3-t2v","prompt":"move","images":["https://cdn.example/a.png"]}`, false},
		{"H3 image rejects audio", `{"model":"hailuo-h3-i2v","prompt":"move","images":["https://cdn.example/a.png"],"metadata":{"audio_urls":["https://cdn.example/a.mp3"]}}`, false},
		{"Hailuo one image", `{"model":"hailuo-2.3-i2v-standard","prompt":"move","images":["https://cdn.example/a.png"]}`, true},
		{"Hailuo rejects tail frame", `{"model":"hailuo-2.3-i2v-standard","prompt":"move","images":["https://cdn.example/a.png","https://cdn.example/b.png"]}`, false},
		{"no new V2", `{"model":"MiniMax-H3","prompt":"move"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTaskContext(http.MethodPost, "/v1/videos", tc.body)
			err := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, &relaycommon.RelayInfo{})
			if tc.valid {
				require.Nil(t, err)
			} else {
				require.NotNil(t, err)
			}
		})
	}
}

func TestMiniMaxEstimateUsesSubmissionParametersAndSiteSurcharge(t *testing.T) {
	previousFX := operation_setting.USDExchangeRate
	previousQuotaPerUnit := common.QuotaPerUnit
	operation_setting.USDExchangeRate = 7
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		operation_setting.USDExchangeRate = previousFX
		common.QuotaPerUnit = previousQuotaPerUnit
	})
	common.OptionMapRWMutex.Lock()
	previous, existed := common.OptionMap[operation_setting.MiniMaxPriceOptionKey]
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = `{"*":0.02}`
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = previous
		} else {
			delete(common.OptionMap, operation_setting.MiniMaxPriceOptionKey)
		}
	})
	c, info := validateRequest(t, "/v1/videos", `{"model":"minimax-h3-ow-t2v","prompt":"move","seconds":"10","metadata":{"resolution":"768P","audio_url":"https://cdn.example/a.mp3"}}`)
	info.UpstreamModelName = info.OriginModelName
	reader, err := (&TaskAdaptor{}).BuildRequestBody(c, info)
	require.NoError(t, err)
	expected, err := io.ReadAll(reader)
	require.NoError(t, err)
	var response atomic.Value
	response.Store(`{"estimate_available":true,"amount":1,"currency":"CNY","approximate":true,"confidence":"low","range":{"low":0.8,"high":1.4},"basis":"rate"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/video/generations/estimate", r.URL.Path)
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		body, readErr := io.ReadAll(r.Body)
		assert.NoError(t, readErr)
		assert.JSONEq(t, string(expected), string(body))
		_, _ = fmt.Fprint(w, response.Load().(string))
	}))
	defer server.Close()
	adaptor := &TaskAdaptor{baseURL: server.URL, apiKey: "test-key"}
	quote, err := adaptor.EstimatePrice(c, info, 1.5)
	require.NoError(t, err)
	require.NotNil(t, quote.Amount)
	assert.InDelta(t, 1.2*1.5, *quote.Amount, 1e-12)
	assert.Equal(t, "USD", quote.Currency)
	assert.InDelta(t, 1.0*1.5, *quote.Range.Low, 1e-12)
	assert.InDelta(t, 1.6*1.5, *quote.Range.High, 1e-12)
	assert.Equal(t, 1200000, quote.Quota)
	savedSnapshot, err := common.Marshal(quote.Snapshot)
	require.NoError(t, err)
	var restoredSnapshot relaycommon.TaskPriceSnapshot
	require.NoError(t, common.Unmarshal(savedSnapshot, &restoredSnapshot))
	operation_setting.USDExchangeRate = 14
	finalAmount := 1.4
	_, finalQuota, clamp, err := restoredSnapshot.Calculate(&relaycommon.TaskUsage{Amount: &finalAmount, Currency: "CNY"})
	require.NoError(t, err)
	assert.Nil(t, clamp)
	assert.Equal(t, 1200000, finalQuota)
	operation_setting.USDExchangeRate = 7
	public, err := common.Marshal(quote)
	require.NoError(t, err)
	assert.NotContains(t, string(public), "test-key")
	assert.NotContains(t, string(public), "extra_per_second_cny")
	for _, invalidResponse := range []string{
		`{"estimate_available":true,"currency":"CNY"}`,
		`{"estimate_available":true,"amount":-1,"currency":"CNY"}`,
		`{"estimate_available":true,"amount":1,"currency":"EUR"}`,
		`{"estimate_available":true,"amount":1,"currency":"CNY","confidence":"low"}`,
		`{"estimate_available":true,"amount":1,"currency":"CNY","range":{"high":2}}`,
	} {
		response.Store(invalidResponse)
		_, err = adaptor.EstimatePrice(c, info, 1)
		assert.Error(t, err)
	}
	response.Store(`{"estimate_available":false}`)
	quote, err = adaptor.EstimatePrice(c, info, 1)
	require.NoError(t, err)
	assert.False(t, quote.Available)
	assert.Nil(t, quote.Amount)
}

func TestMiniMaxExchangeRateAdjustmentAppliesOnlyToVideoGeneration(t *testing.T) {
	previousFX := operation_setting.USDExchangeRate
	previousQuotaPerUnit := common.QuotaPerUnit
	operation_setting.USDExchangeRate = 7
	common.QuotaPerUnit = 500000
	common.OptionMapRWMutex.Lock()
	previousRules, existed := common.OptionMap[operation_setting.MiniMaxPriceOptionKey]
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = `{}`
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		operation_setting.USDExchangeRate = previousFX
		common.QuotaPerUnit = previousQuotaPerUnit
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = previousRules
		} else {
			delete(common.OptionMap, operation_setting.MiniMaxPriceOptionKey)
		}
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, `{"estimate_available":true,"amount":7,"currency":"CNY","basis":"fixed"}`)
	}))
	defer server.Close()
	for _, test := range []struct {
		name   string
		body   string
		amount float64
	}{
		{
			name:   "video amount includes the exchange rate adjustment",
			body:   `{"model":"minimax-h3-ow-t2v","prompt":"move","seconds":"5"}`,
			amount: 7,
		},
		{
			name:   "Context IR prompt enhancement retains its pricing",
			body:   `{"model":"minmax-h3-context-ir-text","prompt":"move","seconds":"5","metadata":{"ratio":"16:9"}}`,
			amount: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, info := validateRequest(t, "/v1/video/generations", test.body)
			info.UpstreamModelName = info.OriginModelName
			adaptor := &TaskAdaptor{baseURL: server.URL, apiKey: "test-key"}
			quote, err := adaptor.EstimatePrice(c, info, 1)
			require.NoError(t, err)
			require.NotNil(t, quote.Amount)
			assert.Equal(t, test.amount, *quote.Amount)
		})
	}
}
