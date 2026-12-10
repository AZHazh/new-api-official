package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskHistoryFiltersSubmissionSourceBeforePagination(t *testing.T) {
	db := setupVideoGenerationCatalogTest(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}, &model.User{}))
	require.NoError(t, db.Create(&[]model.User{
		{Id: 71, Username: "dashboard-user", AffCode: "source71"},
		{Id: 72, Username: "other-user", AffCode: "source72"},
	}).Error)
	tasks := []model.Task{
		{TaskID: "dashboard_first", UserId: 71, Source: constant.TaskSourceDashboard, Action: "seedance_video", SubmitTime: 100},
		{TaskID: "dashboard_second", UserId: 71, Source: constant.TaskSourceDashboard, Action: "seedance_midjourney_video", SubmitTime: 200},
		{TaskID: "external", UserId: 71, Source: constant.TaskSourceAPI, Action: "seedance_video", SubmitTime: 300},
		{TaskID: "legacy_empty", UserId: 71, Action: "seedance_video", SubmitTime: 400},
		{TaskID: "legacy_null", UserId: 71, Action: "seedance_video", SubmitTime: 500},
		{TaskID: "other_user", UserId: 72, Source: constant.TaskSourceDashboard, Action: "seedance_video", SubmitTime: 600},
		{TaskID: "other_action", UserId: 71, Source: constant.TaskSourceDashboard, Action: "seedance_context_ir", SubmitTime: 700},
		{TaskID: "older_video", UserId: 71, Source: constant.TaskSourceDashboard, Action: "seedance_video", SubmitTime: 50},
	}
	require.NoError(t, db.Create(&tasks).Error)
	require.NoError(t, db.Model(&model.Task{}).Where("task_id = ?", "legacy_null").UpdateColumn("source", nil).Error)

	for _, test := range []struct {
		name   string
		query  string
		admin  bool
		total  int
		taskID string
		source string
	}{
		{name: "user sees only dashboard videos", query: "source=dashboard", total: 2, taskID: "dashboard_second", source: constant.TaskSourceDashboard},
		{name: "second page contains the earlier dashboard video", query: "source=dashboard&p=2", total: 2, taskID: "dashboard_first", source: constant.TaskSourceDashboard},
		{name: "unfiltered task history retains API and legacy tasks", total: 5, taskID: "legacy_null"},
		{name: "API source can still be queried separately", query: "source=api", total: 1, taskID: "external", source: constant.TaskSourceAPI},
		{name: "admin source filter uses the same total and pagination", query: "source=dashboard", admin: true, total: 3, taskID: "other_user", source: constant.TaskSourceDashboard},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Set("id", 71)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/task/self?page_size=1&actions=seedance_video,seedance_midjourney_video&start_timestamp=100&"+test.query, nil)
			if test.admin {
				GetAllTask(c)
			} else {
				GetUserTask(c)
			}

			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			var response struct {
				Success bool `json:"success"`
				Data    struct {
					Total int            `json:"total"`
					Items []*dto.TaskDto `json:"items"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			require.True(t, response.Success)
			assert.Equal(t, test.total, response.Data.Total)
			require.Len(t, response.Data.Items, 1)
			assert.Equal(t, test.taskID, response.Data.Items[0].TaskID)
			assert.Equal(t, test.source, response.Data.Items[0].Source)
		})
	}
}
