package seedance

import (
	"fmt"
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

func TestComfyUIRef768PAdvertisesItsDocumentedGenerationCapabilities(t *testing.T) {
	capability, ok := CapabilityForModel("minimax-h3-comfyui-ref-768p")
	require.True(t, ok)
	result := GenerationCapabilitiesForModel(capability)
	assert.Equal(t, []string{"480p", "672p", "736p", "768p"}, result.Resolutions)
	assert.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "3:2", "2:3"}, result.AspectRatios)
	assert.Equal(t, "768p", result.Defaults.Resolution)
	assert.Equal(t, "16:9", result.Defaults.AspectRatio)
	require.NotNil(t, result.Defaults.Duration)
	assert.Equal(t, 5, *result.Defaults.Duration)
	assert.Equal(t, 3, result.Durations.Min)
	assert.Equal(t, 15, result.Durations.Max)
	assert.True(t, result.Prompt.Required)
	assert.Equal(t, "picture_audio", result.ReferenceStyle)
	require.Len(t, result.Media, 2)
	assert.Equal(t, GenerationMediaCapability{Type: "image", Field: "images", Role: "reference", MaxItems: 9, MaxSizeBytes: 10 << 20}, result.Media[0])
	assert.Equal(t, GenerationMediaCapability{Type: "audio", Field: "metadata.audio_urls", Role: "reference", MaxItems: 3, Accept: "audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav", MaxSizeBytes: 10 << 20}, result.Media[1])
	assert.NotContains(t, result.Requirements, "at_least_one_media")
}

func TestComfyUIRef768PValidatesDocumentedInputsAndReferenceIndices(t *testing.T) {
	for _, test := range []struct {
		name  string
		body  string
		valid bool
	}{
		{name: "text only with defaults", body: `{"prompt":"a teapot rotates"}`, valid: true},
		{name: "image and audio reference tags", body: `{"prompt":"<Picture 1> sings along to <Audio 1>","images":["https://cdn.example/a.png"],"seconds":"3","metadata":{"resolution":"736p","ratio":"1:1","audio_urls":["https://cdn.example/a.wav"]}}`, valid: true},
		{name: "audio without images", body: `{"prompt":"a singer sings along to <Audio 1>","seconds":"15","metadata":{"resolution":"672p","ratio":"2:3","audio_urls":["https://cdn.example/a.mp3"]}}`, valid: true},
		{name: "missing prompt", body: `{}`},
		{name: "too short", body: `{"prompt":"move","seconds":"2"}`},
		{name: "too long", body: `{"prompt":"move","seconds":"16"}`},
		{name: "overflow duration", body: `{"prompt":"move","seconds":"18446744073686646784"}`},
		{name: "unsupported resolution", body: `{"prompt":"move","metadata":{"resolution":"1440p"}}`},
		{name: "unsupported ratio", body: `{"prompt":"move","metadata":{"ratio":"21:9"}}`},
		{name: "unsupported video", body: `{"prompt":"move","metadata":{"video_url":"https://cdn.example/a.mp4"}}`},
		{name: "unsupported seed", body: `{"prompt":"move","metadata":{"seed":1}}`},
		{name: "unsupported prompt extension", body: `{"prompt":"move","metadata":{"prompt_extend":true}}`},
		{name: "picture reference out of range", body: `{"prompt":"<Picture 2> moves","images":["https://cdn.example/a.png"]}`},
		{name: "zero audio reference", body: `{"prompt":"sing to <Audio 0>","metadata":{"audio_urls":["https://cdn.example/a.mp3"]}}`},
		{name: "audio reference out of range", body: `{"prompt":"sing to <Audio 2>","metadata":{"audio_urls":["https://cdn.example/a.mp3"]}}`},
		{name: "too many audio files", body: `{"prompt":"move","metadata":{"audio_urls":["https://cdn.example/a.mp3","https://cdn.example/b.mp3","https://cdn.example/c.mp3","https://cdn.example/d.mp3"]}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var request map[string]any
			require.NoError(t, common.UnmarshalJsonStr(test.body, &request))
			request["model"] = "minimax-h3-comfyui-ref-768p"
			body, err := common.Marshal(request)
			require.NoError(t, err)
			c, _ := newTaskContext(http.MethodPost, "/v1/videos", string(body))
			taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, &relaycommon.RelayInfo{})
			if test.valid {
				require.Nil(t, taskErr)
			} else {
				require.NotNil(t, taskErr)
			}
		})
	}
}

func TestComfyUIQuotesSubmitsAndPollsTheDocumentedProtocol(t *testing.T) {
	for _, test := range []struct {
		model      string
		resolution string
		amount     float64
		quota      int
	}{
		{model: "minimax-h3-comfyui-max", resolution: "480p", amount: 0.1115625, quota: 105781},
		{model: "minimax-h3-comfyui-ref-768p", resolution: "768p", amount: 0.3625, quota: 231250},
	} {
		t.Run(test.model, func(t *testing.T) {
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
					assert.Equal(t, test.model, body["model"])
					assert.Equal(t, test.resolution, body["metadata"].(map[string]any)["resolution"])
				}
				switch r.URL.Path {
				case "/v1/video/generations/estimate":
					_, _ = fmt.Fprintf(w, `{"estimate_available":true,"amount":%g,"currency":"CNY","basis":"rate"}`, test.amount)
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
			c, info := validateRequest(t, "/v1/videos", fmt.Sprintf(`{"model":%q,"prompt":"a teapot rotates"}`, test.model))
			info.UpstreamModelName = info.OriginModelName
			adaptor := &TaskAdaptor{baseURL: server.URL, apiKey: "comfyui-key"}
			quote, err := adaptor.EstimatePrice(c, info, 1)
			require.NoError(t, err)
			require.NotNil(t, quote.Amount)
			assert.InDelta(t, test.amount+0.1, *quote.Amount, 1e-12)
			assert.Equal(t, test.quota, quote.Quota)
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
		})
	}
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
