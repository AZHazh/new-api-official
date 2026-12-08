package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
)

// PreserveVideoSubmissionReceipt retains a known upstream ID when the normal
// acceptance write fails. The worker retries acceptance without creating a task.
func PreserveVideoSubmissionReceipt(taskID int64, upstreamID string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var task Task
		if err := lockForUpdate(tx).First(&task, taskID).Error; err != nil {
			return err
		}
		if task.PrivateData.VideoModel == nil || task.BillingStatus != TaskBillingStatusReserved || (task.Status != TaskStatusSubmitting && task.Status != TaskStatusSubmitPending) || upstreamID == "" {
			return fmt.Errorf("task cannot retain a submission receipt")
		}
		task.PrivateData.UpstreamTaskID = upstreamID
		return tx.Model(&Task{}).Where("id = ?", taskID).Updates(map[string]any{
			"status": TaskStatusSubmitPending, "private_data": task.PrivateData, "next_poll_at": 0,
		}).Error
	})
}

// ConfirmVideoTaskFrozenPrice records an explicit administrative review while
// retaining the original conflict reason and immutable selling price.
func ConfirmVideoTaskFrozenPrice(id int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var task Task
		if err := lockForUpdate(tx).First(&task, id).Error; err != nil {
			return err
		}
		billing := task.PrivateData.BillingContext
		if task.Status != TaskStatusSuccess || task.BillingStatus != TaskBillingStatusReserved || billing == nil || billing.SecondPricing == nil || billing.ReviewReason == "" {
			return fmt.Errorf("task has no pending price review")
		}
		billing.ReviewConfirmed = true
		return tx.Model(&Task{}).Where("id = ?", id).Update("private_data", task.PrivateData).Error
	})
}

func GetTaskBillingRecord(id int64) (*Task, error) {
	var task Task
	err := DB.First(&task, id).Error
	return &task, err
}

// PublicVideoBilling exposes only the site's selling price, never upstream cost.
func (task *Task) PublicVideoBilling() map[string]any {
	if task.PrivateData.BillingContext == nil || task.PrivateData.BillingContext.SecondPricing == nil {
		return nil
	}
	price := task.PrivateData.BillingContext.SecondPricing
	if _, _, clamp, err := price.Calculate(); err != nil || clamp != nil {
		return nil
	}
	result := map[string]any{"status": task.BillingStatus, "currency": "USD", "seconds": price.Seconds, "resolution": price.Resolution, "unit_price_usd": price.UnitPriceUSD, "reserved_amount": float64(task.ReservedQuota) / price.QuotaPerUSD, "pricing_version": price.ConfigVersion}
	if task.BillingStatus == TaskBillingStatusSettled || task.BillingStatus == TaskBillingStatusRefunded {
		result["amount"] = float64(task.Quota) / price.QuotaPerUSD
	}
	if task.Status == TaskStatusSubmitPending {
		result["status"] = "submit_pending"
	}
	if task.BillingError != "" {
		result["reason"] = task.BillingError
	}
	if billing := task.PrivateData.BillingContext; billing.ReviewReason != "" && !billing.ReviewConfirmed {
		result["status"] = "review_pending"
		result["reason"] = billing.ReviewReason
	}
	return result
}

// MarkVideoSubmissionPending preserves the reservation until acceptance is known.
// Refunded legacy SUBMIT_UNKNOWN tasks can never enter this recoverable state.
func MarkVideoSubmissionPending(taskID int64, reason string) (bool, error) {
	var task Task
	if err := DB.First(&task, taskID).Error; err != nil {
		return false, err
	}
	now := GetDBTimestamp()
	retryAt := now + 300
	if constant.TaskTimeoutMinutes > 0 {
		deadline := task.SubmitTime + int64(constant.TaskTimeoutMinutes)*60
		if deadline < retryAt {
			retryAt = deadline
		}
	}
	result := DB.Model(&Task{}).Where("id = ? AND billing_status = ? AND status IN ?", taskID, TaskBillingStatusReserved, []TaskStatus{TaskStatusSubmitting, TaskStatusSubmitPending}).Updates(map[string]any{
		"status": TaskStatusSubmitPending, "fail_reason": reason, "next_poll_at": retryAt, "updated_at": now,
	})
	return result.RowsAffected > 0, result.Error
}
