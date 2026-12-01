package seedance

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComfyUIMaxAdvertisesItsDocumentedGenerationCapabilities(t *testing.T) {
	capability, ok := CapabilityForModel("minimax-h3-comfyui-max")
	require.True(t, ok)
	result := GenerationCapabilitiesForModel(capability)
	assert.True(t, result.Prompt.Required)
	assert.Equal(t, 3, result.Durations.Min)
	assert.Equal(t, 15, result.Durations.Max)
	assert.Equal(t, []string{"480p", "608p", "768p", "896p", "1088p", "1280p", "1440p"}, result.Resolutions)
	assert.Equal(t, []string{"16:9", "9:16"}, result.AspectRatios)
	assert.Equal(t, "480p", result.Defaults.Resolution)
	require.NotNil(t, result.Defaults.Duration)
	assert.Equal(t, 5, *result.Defaults.Duration)
	require.Len(t, result.Media, 2)
	assert.Equal(t, "image", result.Media[0].Type)
	assert.Equal(t, 0, result.Media[0].MinItems)
	assert.Equal(t, 9, result.Media[0].MaxItems)
	assert.Equal(t, "audio", result.Media[1].Type)
	assert.Equal(t, 3, result.Media[1].MaxItems)
	assert.NotContains(t, result.Requirements, "at_least_one_media")
}

func TestComfyUIMaxValidatesTextAndReferenceRequests(t *testing.T) {
	for _, test := range []struct {
		name  string
		body  string
		valid bool
	}{
		{name: "text only with defaults", body: `{"model":"minimax-h3-comfyui-max","prompt":"a teapot rotates"}`, valid: true},
		{name: "image and audio references", body: `{"model":"minimax-h3-comfyui-max","prompt":"<Picture 1> sings","images":["https://cdn.example/a.png"],"seconds":"3","metadata":{"resolution":"1440p","ratio":"9:16","audio_urls":["https://cdn.example/a.mp3"]}}`, valid: true},
		{name: "missing prompt", body: `{"model":"minimax-h3-comfyui-max"}`},
		{name: "too short", body: `{"model":"minimax-h3-comfyui-max","prompt":"move","seconds":"2"}`},
		{name: "too long", body: `{"model":"minimax-h3-comfyui-max","prompt":"move","seconds":"16"}`},
		{name: "unsupported resolution", body: `{"model":"minimax-h3-comfyui-max","prompt":"move","metadata":{"resolution":"1080P"}}`},
		{name: "unsupported ratio", body: `{"model":"minimax-h3-comfyui-max","prompt":"move","metadata":{"ratio":"1:1"}}`},
		{name: "unsupported video reference", body: `{"model":"minimax-h3-comfyui-max","prompt":"move","metadata":{"video_url":"https://cdn.example/a.mp4"}}`},
		{name: "unknown picture reference", body: `{"model":"minimax-h3-comfyui-max","prompt":"<Picture 2> moves","images":["https://cdn.example/a.png"]}`},
		{name: "unsupported audio tag", body: `{"model":"minimax-h3-comfyui-max","prompt":"sing like <Audio 1>","metadata":{"audio_urls":["https://cdn.example/a.mp3"]}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, _ := newTaskContext(http.MethodPost, "/v1/video/generations", test.body)
			err := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, &relaycommon.RelayInfo{})
			if test.valid {
				require.Nil(t, err)
			} else {
				require.NotNil(t, err)
			}
		})
	}
}

func TestComfyUIMaxQuotesSubmitsAndPollsTheDocumentedProtocol(t *testing.T) {
	previousFX, previousQuota := operation_setting.USDExchangeRate, common.QuotaPerUnit
	operation_setting.USDExchangeRate, common.QuotaPerUnit = 7.3, 500000
	common.OptionMapRWMutex.Lock()
	previousRules, existed := common.OptionMap[operation_setting.MiniMaxPriceOptionKey]
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = `{"*":0.02}`
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		operation_setting.USDExchangeRate, common.QuotaPerUnit = previousFX, previousQuota
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[operation_setting.MiniMaxPriceOptionKey] = previousRules
		} else {
			delete(common.OptionMap, operation_setting.MiniMaxPriceOptionKey)
		}
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer comfyui-key", r.Header.Get("Authorization"))
		if r.Method == http.MethodPost {
			var body map[string]any
			require.NoError(t, common.DecodeJson(r.Body, &body))
			assert.Equal(t, "5", body["seconds"])
			assert.Equal(t, "minimax-h3-comfyui-max", body["model"])
			assert.Equal(t, "480p", body["metadata"].(map[string]any)["resolution"])
		}
		switch r.URL.Path {
		case "/v1/video/generations/estimate":
			_, _ = io.WriteString(w, `{"estimate_available":true,"amount":0.1115625,"currency":"CNY","basis":"rate"}`)
		case "/v1/video/generations":
			_, _ = io.WriteString(w, `{"code":"success","data":{"task_id":"upstream-comfyui","status":"SUBMITTED"}}`)
		case "/v1/video/generations/upstream-comfyui":
			_, _ = io.WriteString(w, `{"code":"success","usage":{"amount":0.12,"currency":"CNY"},"data":{"task_id":"upstream-comfyui","status":"SUCCESS","progress":"100%","result_url":"https://cdn.example/private-result.mp4"}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c, info := validateRequest(t, "/v1/videos", `{"model":"minimax-h3-comfyui-max","prompt":"a teapot rotates"}`)
	info.UpstreamModelName = info.OriginModelName
	adaptor := &TaskAdaptor{baseURL: server.URL, apiKey: "comfyui-key"}
	quote, err := adaptor.EstimatePrice(c, info, 1)
	require.NoError(t, err)
	require.NotNil(t, quote.Amount)
	assert.InDelta(t, 0.2115625, *quote.Amount, 1e-12)
	assert.Equal(t, 105781, quote.Quota)
	body, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	response, err := adaptor.DoRequest(c, info, body)
	require.NoError(t, err)
	upstreamID, safeData, taskErr := adaptor.DoResponse(c, response, info)
	require.Nil(t, taskErr)
	assert.Equal(t, "upstream-comfyui", upstreamID)
	assert.NotContains(t, string(safeData), upstreamID)
	response, err = adaptor.FetchTask(server.URL, "comfyui-key", map[string]any{"task_id": upstreamID, "action": ActionVideo, "model": info.UpstreamModelName}, "")
	require.NoError(t, err)
	responseBody, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	task := &model.Task{TaskID: "task_public", Action: ActionVideo, Properties: model.Properties{UpstreamModelName: info.UpstreamModelName}}
	result, safeData, urls, _, _, err := adaptor.ParseTaskResultForTask(responseBody, task)
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Equal(t, []string{"https://cdn.example/private-result.mp4"}, urls)
	assert.NotContains(t, string(safeData), "private-result.mp4")
	assert.NotContains(t, string(safeData), "upstream-comfyui")
	assert.Contains(t, string(safeData), "/v1/videos/task_public/content")
	amount, quota, clamp, err := quote.Snapshot.Calculate(result.Usage)
	require.NoError(t, err)
	assert.Nil(t, clamp)
	assert.InDelta(t, 0.22, amount, 1e-12)
	assert.Equal(t, 110000, quota)
}

func TestComfyUIMaxPollPreservesUsageFromTaskEnvelopeWithNumericID(t *testing.T) {
	response := []byte(`{"code":"success","data":{"id":2983459,"task_id":"upstream-comfyui","status":"SUCCESS","progress":"100%","usage":{"amount":0.111562,"currency":"¥"},"result_url":"https://cdn.example/result.mp4?sig=private","data":{"id":"upstream-comfyui","model":"minimax-h3-comfyui-max","status":"succeeded","content":{"video_url":"https://cdn.example/result.mp4?sig=private"},"usage":{"completion_tokens":44625,"total_tokens":44625}}}}`)
	task := &model.Task{TaskID: "task_public", Action: ActionVideo, Properties: model.Properties{UpstreamModelName: "minimax-h3-comfyui-max"}}
	result, safeData, urls, _, _, err := (&TaskAdaptor{}).ParseTaskResultForTask(response, task)
	require.NoError(t, err)
	assert.Equal(t, "upstream-comfyui", result.TaskID)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Equal(t, "100%", result.Progress)
	require.NotNil(t, result.Usage)
	require.NotNil(t, result.Usage.Amount)
	assert.Equal(t, 0.111562, *result.Usage.Amount)
	assert.Equal(t, "¥", result.Usage.Currency)
	assert.Equal(t, []string{"https://cdn.example/result.mp4?sig=private"}, urls)
	assert.Contains(t, string(safeData), "/v1/videos/task_public/content")
	assert.NotContains(t, string(safeData), "sig=private")
	assert.NotContains(t, string(safeData), "upstream-comfyui")
	price := &relaycommon.TaskPriceSnapshot{USDToCNY: 7.3, QuotaPerUSD: 500000, ApplyExchangeRate: true, GroupRatio: 1, Seconds: 5, ExtraPerSecondCNY: 0.15}
	_, quota, clamp, err := price.Calculate(result.Usage)
	require.NoError(t, err)
	assert.Nil(t, clamp)
	assert.Equal(t, 430781, quota)
}

func TestComfyUIMaxSubmitUsesOpaqueTaskIDInsteadOfNumericRecordID(t *testing.T) {
	for _, body := range []string{
		`{"code":"success","data":{"id":2983459,"task_id":"upstream-comfyui","status":"SUBMITTED"}}`,
		`{"id":"upstream-comfyui","status":"submitted"}`,
	} {
		c, _ := newTaskContext(http.MethodPost, "/v1/videos", `{}`)
		info := &relaycommon.RelayInfo{OriginModelName: "minimax-h3-comfyui-max", TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: ActionVideo}}
		upstreamID, data, taskErr := (&TaskAdaptor{}).DoResponse(c, upstreamResponse(http.StatusOK, body), info)
		require.Nil(t, taskErr)
		assert.Equal(t, "upstream-comfyui", upstreamID)
		assert.NotContains(t, string(data), "2983459")
		assert.NotContains(t, string(data), "upstream-comfyui")
	}
}
