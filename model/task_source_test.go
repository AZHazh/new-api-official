package model

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitTaskPersistsServerSubmissionSource(t *testing.T) {
	truncateTables(t)
	for _, test := range []struct {
		name      string
		dashboard bool
		want      string
	}{
		{name: "API ignores client-supplied source", want: constant.TaskSourceAPI},
		{name: "dashboard retains source after rewriting the request path", dashboard: true, want: constant.TaskSourceDashboard},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos?source=dashboard", strings.NewReader(`{"source":"dashboard"}`))
			c.Request.Header.Set("X-Task-Source", "dashboard")
			common.SetContextKey(c, constant.ContextKeyUserId, 71)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSeedance)
			common.SetContextKey(c, constant.ContextKeyChannelId, 81)
			if test.dashboard {
				c.Set("video_session_request", true)
			}
			info, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
			require.NoError(t, err)
			info.InitChannelMeta(c)
			task := InitTask(constant.TaskPlatformSeedance, info)
			require.NoError(t, task.Insert())

			var stored Task
			require.NoError(t, DB.First(&stored, task.ID).Error)
			assert.Equal(t, test.want, stored.Source)
		})
	}
}
