package controller

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUploadSelectsConfiguredMiniMaxModelAndIgnoresUnrelatedMultiKeyChannel(t *testing.T) {
	db := setupVideoGenerationCatalogTest(t)
	previous := video_setting.Snapshot()
	t.Cleanup(func() {
		previous.Version = video_setting.Snapshot().Version + 1
		raw, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, video_setting.Load(string(raw)))
	})
	var definition video_setting.Model
	require.NoError(t, common.UnmarshalJsonStr(`{"protocol":"videos","capabilities":{"prompt":{"supported":true},"resolutions":["768p"],"durations":{"supported":true,"values":[5]},"defaults":{"duration":5,"resolution":"768p"}}}`, &definition))
	raw, err := common.Marshal(video_setting.Catalog{Version: previous.Version + 1, Models: map[string]video_setting.Model{"new-video-alias": definition}})
	require.NoError(t, err)
	require.NoError(t, video_setting.Load(string(raw)))
	mapping := `{"new-video-alias":"not-in-code"}`
	miniMax := &model.Channel{Id: 9101, Type: constant.ChannelTypeMiniMax, Key: "key", Models: "new-video-alias", Group: "default", Status: common.ChannelStatusEnabled, ModelMapping: &mapping}
	unrelated := &model.Channel{Id: 9100, Type: constant.ChannelTypeSeedance, Key: "one\ntwo", Models: "seedance-2.0-mini-t2v", Group: "default", Status: common.ChannelStatusEnabled, ChannelInfo: model.ChannelInfo{IsMultiKey: true}}
	require.NoError(t, db.Create(unrelated).Error)
	require.NoError(t, db.Create(miniMax).Error)
	for _, ch := range []*model.Channel{unrelated, miniMax} {
		require.NoError(t, db.Create(&model.Ability{ChannelId: ch.Id, Model: ch.Models, Group: "default", Enabled: true}).Error)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/files/upload?model=new-video-alias", nil)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
	selected, name, err := selectSeedanceUploadChannel(c)
	require.NoError(t, err)
	assert.Equal(t, miniMax.Id, selected.Id)
	assert.Equal(t, "new-video-alias", name)
}
