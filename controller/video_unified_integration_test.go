package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/task/seedance"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercises an unregistered public/upstream model through the real estimate,
// submission, polling and durable accounting paths with a simulated provider.
func TestConfiguredVideoEndToEnd(t *testing.T) {
	for _, route := range []struct {
		channelType int
		protocol    string
		groupRatio  float64
	}{
		{constant.ChannelTypeMiniMax, video_setting.ProtocolVideos, 1.5},
		{constant.ChannelTypeSeedance, video_setting.ProtocolVideos, 1.5},
		{constant.ChannelTypeMiniMax, video_setting.ProtocolLegacy, 1.5},
		{constant.ChannelTypeMiniMax, video_setting.ProtocolMiniMax, 1.5},
		{constant.ChannelTypeMiniMax, video_setting.ProtocolVideos, 0},
	} {
		for _, failed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/%s/group=%g/failed=%v", route.channelType, route.protocol, route.groupRatio, failed), func(t *testing.T) {
				db := setupVideoGenerationCatalogTest(t)
				require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(fmt.Sprintf(`{"default":%g}`, route.groupRatio)))
				require.NoError(t, db.AutoMigrate(&model.Task{}, &model.TaskBillingEvent{}, &model.User{}, &model.Token{}, &model.Log{}, &model.UserSubscription{}, &model.SubscriptionPlan{}, &model.SubscriptionPreConsumeRecord{}))
				previous := video_setting.Snapshot()
				t.Cleanup(func() {
					previous.Version = video_setting.Snapshot().Version + 1
					raw, err := common.Marshal(previous)
					require.NoError(t, err)
					require.NoError(t, video_setting.Load(string(raw)))
				})
				var definition video_setting.Model
				require.NoError(t, common.UnmarshalJsonStr(`{"protocol":"videos","billing_mode":"per_second","second_prices":{"768p":0.2},"capabilities":{"prompt":{"supported":true,"required":true,"max_length":1000},"durations":{"supported":true,"values":[5,10]},"resolutions":["768p"],"defaults":{"duration":5,"resolution":"768p"}}}`, &definition))
				definition.Protocol = route.protocol
				catalog := video_setting.Catalog{Version: previous.Version + 1, Models: map[string]video_setting.Model{"custom-video-model-v1": definition}}
				raw, err := common.Marshal(catalog)
				require.NoError(t, err)
				require.NoError(t, video_setting.Load(string(raw)))

				submits, queries := 0, 0
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, "Bearer selected-key", r.Header.Get("Authorization"))
					w.Header().Set("Content-Type", "application/json")
					if r.Method == http.MethodPost {
						submits++
						var request map[string]any
						assert.NoError(t, common.DecodeJson(r.Body, &request))
						assert.Equal(t, "unregistered-upstream-v9", request["model"])
						if route.protocol == video_setting.ProtocolMiniMax {
							fmt.Fprint(w, `{"task_id":"provider-id","base_resp":{"status_code":0}}`)
						} else {
							fmt.Fprint(w, `{"id":"provider-id","task_id":"provider-id","status":"queued"}`)
						}
						return
					}
					queries++
					if strings.Contains(r.URL.Path, "/files/retrieve") {
						fmt.Fprint(w, `{"file":{"download_url":"https://cdn.example/video.mp4?signature=private"},"base_resp":{"status_code":0}}`)
					} else if route.protocol == video_setting.ProtocolMiniMax {
						status := "Success"
						if failed {
							status = "Fail"
						}
						fmt.Fprintf(w, `{"task_id":"provider-id","status":%q,"file_id":"file-id","base_resp":{"status_code":0}}`, status)
					} else {
						status := "completed"
						if failed {
							status = "failed"
						}
						fmt.Fprintf(w, `{"id":"provider-id","task_id":"provider-id","status":%q,"duration":5.2,"metadata":{"url":"https://cdn.example/video.mp4?signature=private"},"result_url":"https://cdn.example/video.mp4?signature=private","usage":{"amount":0.9,"currency":"USD"}}`, status)
					}
				}))
				t.Cleanup(server.Close)
				mapping := `{"custom-video-model-v1":"unregistered-upstream-v9"}`
				channel := &model.Channel{Id: 9001, Type: route.channelType, Key: "other-key\nselected-key", BaseURL: &server.URL, Status: common.ChannelStatusEnabled, Models: "custom-video-model-v1", Group: "default", ModelMapping: &mapping}
				require.NoError(t, db.Create(channel).Error)
				require.NoError(t, db.Create(&model.Ability{ChannelId: channel.Id, Model: channel.Models, Group: "default", Enabled: true}).Error)
				require.NoError(t, db.Create(&model.User{Id: 9001, Username: "video-contract", Quota: 5000000, Group: "default", Status: common.UserStatusEnabled}).Error)
				visible, err := buildVideoGenerationCatalog(&model.UserBase{Id: 9001, Group: "default"}, "default", []string{"default"})
				require.NoError(t, err)
				require.Len(t, visible.Models, 1)
				assert.Equal(t, "per_second", visible.Models[0].BillingMode)

				newContext := func() (*gin.Context, *httptest.ResponseRecorder) {
					recorder := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(recorder)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"custom-video-model-v1","prompt":"sunrise"}`))
					c.Request.Header.Set("Content-Type", "application/json")
					common.SetContextKey(c, constant.ContextKeyChannelType, route.channelType)
					common.SetContextKey(c, constant.ContextKeyChannelId, channel.Id)
					common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, server.URL)
					common.SetContextKey(c, constant.ContextKeyChannelKey, "selected-key")
					common.SetContextKey(c, constant.ContextKeyChannelIsMultiKey, true)
					common.SetContextKey(c, constant.ContextKeyUserId, 9001)
					common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
					common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
					c.Set("model_mapping", mapping)
					c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
					return c, recorder
				}
				c, recorder := newContext()
				EstimateVideoGeneration(c)
				require.Equal(t, 200, recorder.Code, recorder.Body.String())
				var estimate struct {
					Data seedance.PriceEstimate `json:"data"`
				}
				require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &estimate))
				require.NotNil(t, estimate.Data.Amount)
				assert.Equal(t, route.groupRatio, *estimate.Data.Amount)
				expectedQuota := common.QuotaRound(*estimate.Data.Amount * common.QuotaPerUnit)
				assert.Zero(t, submits)
				c, _ = newContext()
				info := &relaycommon.RelayInfo{OriginModelName: "custom-video-model-v1", UserId: 9001, UserGroup: "default", UsingGroup: "default", TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
				info.UserSetting.BillingPreference = "wallet_only"
				result, taskErr := relay.RelayTaskSubmit(c, info)
				require.Nil(t, taskErr)
				require.NotNil(t, result.Task)
				assert.Equal(t, expectedQuota, result.Task.ReservedQuota)
				assert.Equal(t, 1, submits)

				// Removing the current model configuration cannot change the task's
				// frozen protocol, selling price or query credential.
				raw, err = common.Marshal(video_setting.Catalog{Version: catalog.Version + 1, Models: map[string]video_setting.Model{}})
				require.NoError(t, err)
				require.NoError(t, video_setting.Load(string(raw)))
				oldFactory, oldTaskFactory := service.GetTaskAdaptorFunc, service.GetTaskAdaptorForTaskFunc
				service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor { return relay.GetTaskAdaptor(platform) }
				service.GetTaskAdaptorForTaskFunc = func(task *model.Task) service.TaskPollingAdaptor { return relay.GetTaskAdaptorForTask(task) }
				t.Cleanup(func() { service.GetTaskAdaptorFunc, service.GetTaskAdaptorForTaskFunc = oldFactory, oldTaskFactory })
				require.NoError(t, service.UpdateVideoTasks(context.Background(), result.Task.Platform, map[int][]string{channel.Id: {"provider-id"}}, map[string]*model.Task{"provider-id": result.Task}))
				service.RunTaskBillingWorkerOnce(context.Background(), 20)
				var stored model.Task
				require.NoError(t, db.First(&stored, result.Task.ID).Error)
				var user model.User
				require.NoError(t, db.First(&user, 9001).Error)
				if failed {
					assert.Equal(t, model.TaskBillingStatusRefunded, stored.BillingStatus)
					assert.Equal(t, 5000000, user.Quota)
				} else {
					assert.Equal(t, model.TaskBillingStatusSettled, stored.BillingStatus)
					assert.Equal(t, 5000000-expectedQuota, user.Quota)
					assert.Equal(t, *estimate.Data.Amount, stored.PublicVideoBilling()["amount"])
				}
				assert.Positive(t, queries)
				assert.NotContains(t, string(relay.TaskModel2Dto(&stored).Data), "signature=private")
			})
		}
	}
}
