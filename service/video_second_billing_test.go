package service

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecondVideoBillingSettlesAndRefundsFromPersistedSnapshots(t *testing.T) {
	for _, source := range []string{"wallet_only", "subscription_only"} {
		for _, failed := range []bool{false, true} {
			t.Run(source+map[bool]string{true: "/failure", false: "/success"}[failed], func(t *testing.T) {
				truncate(t)
				seedUser(t, 801, 10000)
				seedToken(t, 801, 801, "second-billing", 10000)
				seedChannel(t, 801)
				if source == "subscription_only" {
					require.NoError(t, model.DB.Create(&model.SubscriptionPlan{Id: 801, Title: "video", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, QuotaResetPeriod: model.SubscriptionResetNever}).Error)
					require.NoError(t, model.DB.Create(&model.UserSubscription{Id: 801, UserId: 801, PlanId: 801, AmountTotal: 10000, Status: "active", StartTime: time.Now().Add(-time.Hour).Unix(), EndTime: time.Now().Add(time.Hour).Unix()}).Error)
				}
				task := makeDurableTask(801, 801, 801)
				task.TaskID = model.GenerateTaskID()
				task.Platform = constant.TaskPlatform("35")
				task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos, BillingMode: video_setting.BillingPerSecond}
				task.PrivateData.BillingContext = &model.TaskBillingContext{SecondPricing: &relaycommon.VideoPriceSnapshot{UnitPriceUSD: 0.2, Seconds: 5, Resolution: "768p", GroupRatio: 1, QuotaPerUSD: 1000, ConfigVersion: 7, MaxOverdraftQuota: 100}}
				require.NoError(t, task.Insert())
				_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 1000, source)
				require.NoError(t, err)
				_, _, err = AcceptTaskSubmissionDurably(task.ID, "new-upstream-id", model.TaskStatusQueued, nil)
				require.NoError(t, err)
				if failed {
					_, err = MarkTaskRefundPendingDurably(task.ID, model.TaskStatusQueued, model.TaskStatusFailure, "generation failed")
					require.NoError(t, err)
				} else {
					completed := getDurableTask(t, task.ID)
					completed.Status = model.TaskStatusSuccess
					// Playback duration and the upstream cost are deliberately different.
					completed.Data = []byte(`{"duration":5.2,"usage":{"amount":0.9,"currency":"USD"}}`)
					_, err = completed.UpdateWithStatus(model.TaskStatusQueued)
					require.NoError(t, err)
				}
				summary := RunTaskBillingWorkerOnce(context.Background(), 20)
				if failed {
					assert.Equal(t, 1, summary.Refunded)
				} else {
					assert.Equal(t, 1, summary.Settled)
				}
				RunTaskBillingWorkerOnce(context.Background(), 20)
				stored := getDurableTask(t, task.ID)
				expected := 1000
				if failed {
					expected = 0
				}
				assert.Equal(t, expected, stored.Quota)
				assert.Equal(t, float64(expected)/1000, stored.PublicVideoBilling()["amount"])
				quota, used, requests := getUserBillingStats(t, 801)
				assert.Equal(t, expected, used)
				assert.Equal(t, 1, requests)
				if source == "wallet_only" {
					assert.Equal(t, 10000-expected, quota)
				} else {
					assert.Equal(t, 10000, quota)
					assert.Equal(t, int64(expected), getSubscriptionUsed(t, 801))
				}
				assert.Equal(t, 10000-expected, getTokenRemainQuota(t, 801))
			})
		}
	}
}

func TestSecondVideoSettlementSharesWalletOverdraftLimit(t *testing.T) {
	truncate(t)
	seedUser(t, 802, 200)
	seedToken(t, 802, 802, "second-overdraft", 1000)
	seedChannel(t, 802)
	var tasks []*model.Task
	for i := 0; i < 2; i++ {
		task := makeDurableTask(802, 802, 802)
		task.TaskID = model.GenerateTaskID()
		task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos}
		task.PrivateData.BillingContext = &model.TaskBillingContext{SecondPricing: &relaycommon.VideoPriceSnapshot{UnitPriceUSD: 0.032, Seconds: 5, Resolution: "768p", GroupRatio: 1, QuotaPerUSD: 1000, MaxOverdraftQuota: 100}}
		require.NoError(t, task.Insert())
		_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 100, "wallet_only")
		require.NoError(t, err)
		_, _, err = AcceptTaskSubmissionDurably(task.ID, "upstream", model.TaskStatusQueued, nil)
		require.NoError(t, err)
		task = getDurableTask(t, task.ID)
		task.Status = model.TaskStatusSuccess
		_, err = task.UpdateWithStatus(model.TaskStatusQueued)
		require.NoError(t, err)
		tasks = append(tasks, task)
	}
	results := make(chan error, len(tasks))
	for _, task := range tasks {
		go func() { _, err := SettleTaskQuotaDurably(context.Background(), task.ID); results <- err }()
	}
	failed := 0
	for range tasks {
		if err := <-results; err != nil {
			require.ErrorContains(t, err, "overdraft limit")
			failed++
		}
	}
	require.Equal(t, 1, failed)
	var pending *model.Task
	for _, task := range tasks {
		stored := getDurableTask(t, task.ID)
		if stored.BillingStatus == model.TaskBillingStatusReserved {
			pending = stored
		}
	}
	require.NotNil(t, pending)
	quota, _, _ := getUserBillingStats(t, 802)
	assert.Equal(t, -60, quota)
	assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), pending.Status)
	// Top up only enough to reach the shared -$0.10 boundary.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 802).Update("quota", -40).Error)
	_, err := SettleTaskQuotaDurably(context.Background(), pending.ID)
	require.NoError(t, err)
	quota, _, _ = getUserBillingStats(t, 802)
	assert.Equal(t, -100, quota)
}

func TestSecondVideoReservationNeverUsesOverdraft(t *testing.T) {
	truncate(t)
	seedUser(t, 803, 99)
	seedChannel(t, 803)
	task := makeDurableTask(803, 803, 0)
	task.TaskID = model.GenerateTaskID()
	task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos}
	require.NoError(t, task.Insert())
	_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 100, "wallet_only")
	require.ErrorIs(t, err, model.ErrTaskBillingInsufficientUserQuota)
	quota, used, requests := getUserBillingStats(t, 803)
	assert.Equal(t, 99, quota)
	assert.Zero(t, used)
	assert.Zero(t, requests)
	assert.Zero(t, countTaskBillingEvents(t, task.ID, model.TaskBillingEventReserve))
}

func TestConfiguredVideoUnknownSubmissionKeepsReservationUntilTimeout(t *testing.T) {
	truncate(t)
	seedUser(t, 804, 1000)
	seedChannel(t, 804)
	previousTimeout := constant.TaskTimeoutMinutes
	constant.TaskTimeoutMinutes = 60
	t.Cleanup(func() { constant.TaskTimeoutMinutes = previousTimeout })
	task := makeDurableTask(804, 804, 0)
	task.TaskID = model.GenerateTaskID()
	task.SubmitTime = time.Now().Add(-5 * time.Minute).Unix()
	task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos}
	require.NoError(t, task.Insert())
	_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 100, "wallet_only")
	require.NoError(t, err)
	_, err = model.ExpireStaleSubmittingReservedTask(task.ID, time.Now().Unix(), "submission result unknown")
	require.NoError(t, err)
	stored := getDurableTask(t, task.ID)
	assert.Equal(t, model.TaskStatus(model.TaskStatusSubmitPending), stored.Status)
	assert.Equal(t, model.TaskBillingStatusReserved, stored.BillingStatus)
	quota, _, _ := getUserBillingStats(t, 804)
	assert.Equal(t, 900, quota)
	_, won, err := AcceptTaskSubmissionDurably(task.ID, "recovered-upstream", model.TaskStatusQueued, nil)
	require.NoError(t, err)
	assert.True(t, won)
	// A distinct unknown submission expires only at the generation timeout.
	task2 := makeDurableTask(804, 804, 0)
	task2.TaskID = model.GenerateTaskID()
	task2.PrivateData.VideoModel = task.PrivateData.VideoModel
	task2.SubmitTime = time.Now().Add(-2 * time.Hour).Unix()
	require.NoError(t, task2.Insert())
	_, err = ReserveTaskQuotaDurably(context.Background(), task2.ID, 100, "wallet_only")
	require.NoError(t, err)
	_, err = model.ExpireStaleSubmittingReservedTask(task2.ID, time.Now().Unix(), "submission timed out")
	require.NoError(t, err)
	_, err = RefundTaskQuotaDurably(context.Background(), task2.ID, "submission timed out")
	require.NoError(t, err)
	_, _, err = AcceptTaskSubmissionDurably(task2.ID, "late-upstream", model.TaskStatusQueued, nil)
	require.Error(t, err)
	assert.Equal(t, model.TaskBillingStatusRefunded, getDurableTask(t, task2.ID).BillingStatus)
}

func TestSecondVideoReviewAndSubmissionReceiptRecovery(t *testing.T) {
	truncate(t)
	seedUser(t, 805, 1000)
	seedChannel(t, 805)
	task := makeDurableTask(805, 805, 0)
	task.TaskID = model.GenerateTaskID()
	task.SubmitTime = time.Now().Add(-10 * time.Minute).Unix()
	task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos}
	task.PrivateData.BillingContext = &model.TaskBillingContext{SecondPricing: &relaycommon.VideoPriceSnapshot{UnitPriceUSD: 0.02, Seconds: 5, Resolution: "768p", GroupRatio: 1, QuotaPerUSD: 1000, MaxOverdraftQuota: 100}, ReviewReason: "conflicting request echo"}
	require.NoError(t, task.Insert())
	_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 100, "wallet_only")
	require.NoError(t, err)
	require.NoError(t, model.PreserveVideoSubmissionReceipt(task.ID, "known-upstream-id"))
	RunTaskBillingWorkerOnce(context.Background(), 20)
	stored := getDurableTask(t, task.ID)
	assert.Equal(t, "known-upstream-id", stored.PrivateData.UpstreamTaskID)
	require.Equal(t, model.TaskStatus(model.TaskStatusQueued), stored.Status)
	stored.Status = model.TaskStatusSuccess
	_, err = stored.UpdateWithStatus(model.TaskStatusQueued)
	require.NoError(t, err)
	_, err = SettleTaskQuotaDurably(context.Background(), task.ID)
	require.Error(t, err)
	assert.Equal(t, "review_pending", getDurableTask(t, task.ID).PublicVideoBilling()["status"])
	require.NoError(t, model.ConfirmVideoTaskFrozenPrice(task.ID))
	_, err = SettleTaskQuotaDurably(context.Background(), task.ID)
	require.NoError(t, err)
	stored = getDurableTask(t, task.ID)
	assert.Equal(t, model.TaskBillingStatusSettled, stored.BillingStatus)
	assert.Equal(t, "conflicting request echo", stored.PrivateData.BillingContext.ReviewReason)
	assert.Equal(t, 0.1, stored.PublicVideoBilling()["amount"])
}

func TestSecondVideoOverdraftDoesNotRelaxTokenOrSubscriptionLimits(t *testing.T) {
	for _, source := range []string{"wallet_only", "subscription_only"} {
		t.Run(source, func(t *testing.T) {
			truncate(t)
			seedUser(t, 806, 100)
			seedToken(t, 806, 806, "limited-video", 100)
			seedChannel(t, 806)
			if source == "subscription_only" {
				require.NoError(t, model.DB.Create(&model.SubscriptionPlan{Id: 806, Title: "video", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, QuotaResetPeriod: model.SubscriptionResetNever}).Error)
				require.NoError(t, model.DB.Create(&model.UserSubscription{Id: 806, UserId: 806, PlanId: 806, AmountTotal: 100, Status: "active", StartTime: time.Now().Add(-time.Hour).Unix(), EndTime: time.Now().Add(time.Hour).Unix()}).Error)
				// Leave enough token quota to isolate the subscription boundary.
				require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", 806).Update("remain_quota", 1000).Error)
			}
			task := makeDurableTask(806, 806, 806)
			task.TaskID = model.GenerateTaskID()
			task.PrivateData.VideoModel = &video_setting.Model{Protocol: video_setting.ProtocolVideos}
			task.PrivateData.BillingContext = &model.TaskBillingContext{SecondPricing: &relaycommon.VideoPriceSnapshot{UnitPriceUSD: 0.03, Seconds: 5, Resolution: "768p", GroupRatio: 1, QuotaPerUSD: 1000, MaxOverdraftQuota: 100}}
			require.NoError(t, task.Insert())
			_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 100, source)
			require.NoError(t, err)
			_, _, err = AcceptTaskSubmissionDurably(task.ID, "upstream", model.TaskStatusQueued, nil)
			require.NoError(t, err)
			stored := getDurableTask(t, task.ID)
			stored.Status = model.TaskStatusSuccess
			_, err = stored.UpdateWithStatus(model.TaskStatusQueued)
			require.NoError(t, err)
			_, err = SettleTaskQuotaDurably(context.Background(), task.ID)
			require.Error(t, err)
			assert.Equal(t, model.TaskBillingStatusReserved, getDurableTask(t, task.ID).BillingStatus)
			quota, used, _ := getUserBillingStats(t, 806)
			assert.Equal(t, 100, used)
			if source == "wallet_only" {
				assert.Zero(t, quota)
				assert.Zero(t, getTokenRemainQuota(t, 806))
			} else {
				assert.Equal(t, 100, quota)
				assert.Equal(t, int64(100), getSubscriptionUsed(t, 806))
				assert.Equal(t, 900, getTokenRemainQuota(t, 806))
			}
		})
	}
}
