package controller

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func RetryVideoTaskBilling(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid task ID")
		return
	}
	task, err := model.GetTaskBillingRecord(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if task.PrivateData.VideoModel == nil {
		common.ApiErrorMsg(c, "task does not use configured video billing")
		return
	}
	var request struct {
		ConfirmFrozenPrice bool `json:"confirm_frozen_price"`
	}
	if c.Request.ContentLength != 0 {
		if err := common.DecodeJson(c.Request.Body, &request); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if request.ConfirmFrozenPrice {
		if err := model.ConfirmVideoTaskFrozenPrice(id); err != nil {
			common.ApiError(c, err)
			return
		}
		recordManageAudit(c, "video_task.price_review_confirm", map[string]interface{}{"task_id": task.TaskID})
	}
	switch {
	case task.Status == model.TaskStatusSuccess && task.BillingStatus == model.TaskBillingStatusReserved:
		_, err = service.SettleTaskQuotaDurably(c.Request.Context(), id)
	case task.BillingStatus == model.TaskBillingStatusRefundPending:
		_, err = service.RefundTaskQuotaDurably(c.Request.Context(), id, task.FailReason)
	default:
		err = fmt.Errorf("task has no retryable billing operation")
	}
	recordManageAudit(c, "video_task.billing_retry", map[string]interface{}{"task_id": task.TaskID, "success": err == nil})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// RecoverVideoSubmission records a known upstream ID without submitting again.
func RecoverVideoSubmission(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid task ID")
		return
	}
	var request struct {
		UpstreamTaskID string `json:"upstream_task_id"`
	}
	if err = common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.UpstreamTaskID == "" || len(request.UpstreamTaskID) > 256 || strings.ContainsAny(request.UpstreamTaskID, "/\\?# \t\r\n") {
		common.ApiErrorMsg(c, "invalid upstream task ID")
		return
	}
	task, err := model.GetTaskBillingRecord(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if task.PrivateData.VideoModel == nil || task.Status != model.TaskStatusSubmitPending {
		common.ApiErrorMsg(c, "task is not pending submission confirmation")
		return
	}
	_, _, err = service.AcceptTaskSubmissionDurably(id, request.UpstreamTaskID, model.TaskStatusQueued, nil)
	recordManageAudit(c, "video_task.submission_recover", map[string]interface{}{"task_id": task.TaskID, "success": err == nil})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
