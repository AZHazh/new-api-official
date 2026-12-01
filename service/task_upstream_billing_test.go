package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type upstreamUsagePollingAdaptor struct {
	*taskPollingFetchAdaptor
	usage *relaycommon.TaskUsage
}

func (a *upstreamUsagePollingAdaptor) FetchTask(_ string, _ string, _ map[string]any, _ string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewBufferString(`{}`))}, nil
}

func (a *upstreamUsagePollingAdaptor) ParseTaskResultForTask(_ []byte, _ *model.Task) (*relaycommon.TaskInfo, []byte, []string, map[string]string, map[string]string, error) {
	return &relaycommon.TaskInfo{Status: string(model.TaskStatusSuccess), Usage: a.usage}, []byte(`{"status":"completed"}`), []string{"https://cdn.example/a.mp4"}, nil, nil, nil
}

func TestUpstreamTaskPollingWaitsForFinalUsageBeforeSettling(t *testing.T) {
	truncate(t)
	seedUser(t, 253, 10000)
	seedChannel(t, 253)
	task := makeDurableTask(253, 253, 0)
	task.Platform = constant.TaskPlatformSeedance
	task.PrivateData.BillingContext = &model.TaskBillingContext{UpstreamPricing: &relaycommon.TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 1000, GroupRatio: 1, Seconds: 5}}
	require.NoError(t, task.Insert())
	_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 2000, "wallet_only")
	require.NoError(t, err)
	_, _, err = AcceptTaskSubmissionDurably(task.ID, "upstream-253", model.TaskStatusQueued, nil)
	require.NoError(t, err)
	var channel model.Channel
	require.NoError(t, model.DB.First(&channel, 253).Error)
	queued := getDurableTask(t, task.ID)
	tasks := map[string]*model.Task{pollingTaskKey(task.Platform, 253, "upstream-253"): queued}
	adaptor := &upstreamUsagePollingAdaptor{taskPollingFetchAdaptor: &taskPollingFetchAdaptor{}}
	err = updateVideoSingleTask(context.Background(), adaptor, &channel, task.Platform, "upstream-253", tasks)
	require.ErrorContains(t, err, "final task billing is not ready")
	assert.Equal(t, model.TaskStatus(model.TaskStatusQueued), getDurableTask(t, task.ID).Status)
	amount := 1.0
	adaptor.usage = &relaycommon.TaskUsage{Amount: &amount, Currency: "USD"}
	require.NoError(t, updateVideoSingleTask(context.Background(), adaptor, &channel, task.Platform, "upstream-253", tasks))
	completed := getDurableTask(t, task.ID)
	assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), completed.Status)
	assert.Equal(t, model.TaskBillingStatusSettled, completed.BillingStatus)
	assert.Equal(t, 1000, completed.Quota)
}

func TestUpstreamTaskSettlementAdjustsAllBalancesOnce(t *testing.T) {
	for _, source := range []string{"wallet_only", "subscription_only"} {
		for _, finalQuota := range []int{0, 1000, 3000} {
			t.Run(fmt.Sprintf("%s/%d", source, finalQuota), func(t *testing.T) {
				truncate(t)
				ctx := context.Background()
				const userID, tokenID, channelID = 251, 251, 251
				seedUser(t, userID, 10000)
				seedToken(t, tokenID, userID, "upstream-settlement-token", 10000)
				seedChannel(t, channelID)
				if source == "subscription_only" {
					require.NoError(t, model.DB.Create(&model.SubscriptionPlan{Id: 251, Title: "upstream pricing", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, QuotaResetPeriod: model.SubscriptionResetNever}).Error)
					require.NoError(t, model.DB.Create(&model.UserSubscription{Id: 251, UserId: userID, PlanId: 251, AmountTotal: 10000, AmountUsed: 500, Status: "active", StartTime: time.Now().Add(-time.Hour).Unix(), EndTime: time.Now().Add(time.Hour).Unix()}).Error)
				}
				task := makeDurableTask(userID, channelID, tokenID)
				require.NoError(t, task.Insert())
				_, err := ReserveTaskQuotaDurably(ctx, task.ID, 2000, source)
				require.NoError(t, err)
				_, won, err := AcceptTaskSubmissionDurably(task.ID, "upstream-result", model.TaskStatusQueued, nil)
				require.NoError(t, err)
				require.True(t, won)
				queued := getDurableTask(t, task.ID)
				amount := float64(finalQuota) / 1000
				queued.PrivateData.BillingContext = &model.TaskBillingContext{UpstreamPricing: &relaycommon.TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 1000, GroupRatio: 1, Seconds: 5, FinalUsage: &relaycommon.TaskUsage{Amount: &amount, Currency: "USD"}, FinalQuota: &finalQuota}}
				queued.Status = model.TaskStatusSuccess
				won, err = queued.UpdateWithStatus(model.TaskStatusQueued)
				require.NoError(t, err)
				require.True(t, won)
				// Recover solely from persisted state, as after a process restart.
				summary := RunTaskBillingWorkerOnce(ctx, 20)
				require.Equal(t, 1, summary.Settled)
				again, err := SettleTaskQuotaDurably(ctx, task.ID)
				require.NoError(t, err)
				assert.False(t, again.Applied)
				assert.Equal(t, finalQuota, again.Task.Quota)
				assert.Equal(t, 2000, again.Task.ReservedQuota)
				quota, used, requests := getUserBillingStats(t, userID)
				if source == "wallet_only" {
					assert.Equal(t, 10000-finalQuota, quota)
				} else {
					assert.Equal(t, 10000, quota)
					assert.Equal(t, int64(500+finalQuota), getSubscriptionUsed(t, 251))
				}
				assert.Equal(t, finalQuota, used)
				assert.Equal(t, 1, requests)
				assert.Equal(t, 10000-finalQuota, getTokenRemainQuota(t, tokenID))
				assert.Equal(t, finalQuota, getTokenUsedQuota(t, tokenID))
				assert.Equal(t, int64(finalQuota), getChannelUsedQuota(t, channelID))
				assert.Equal(t, int64(1), countTaskBillingEvents(t, task.ID, model.TaskBillingEventSettle))
				var log model.Log
				require.NoError(t, model.LOG_DB.Where("request_id = ?", again.Event.EventKey).First(&log).Error)
				if finalQuota > 2000 {
					assert.Equal(t, model.LogTypeConsume, log.Type)
					assert.Equal(t, finalQuota-2000, log.Quota)
				} else {
					assert.Equal(t, model.LogTypeRefund, log.Type)
					assert.Equal(t, 2000-finalQuota, log.Quota)
				}
			})
		}
	}
}

func TestUpstreamTaskSettlementRequiresVerifiedFinalUsage(t *testing.T) {
	truncate(t)
	seedUser(t, 252, 10000)
	seedChannel(t, 252)
	task := makeDurableTask(252, 252, 0)
	task.PrivateData.BillingContext = &model.TaskBillingContext{UpstreamPricing: &relaycommon.TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 1000, GroupRatio: 1, Seconds: 5}}
	require.NoError(t, task.Insert())
	_, err := ReserveTaskQuotaDurably(context.Background(), task.ID, 2000, "wallet_only")
	require.NoError(t, err)
	require.NoError(t, model.DB.Model(&model.Task{}).Where("id = ?", task.ID).Update("status", model.TaskStatusSuccess).Error)
	_, err = SettleTaskQuotaDurably(context.Background(), task.ID)
	require.ErrorIs(t, err, model.ErrTaskBillingInvalidState)
	assert.Equal(t, model.TaskBillingStatusReserved, getDurableTask(t, task.ID).BillingStatus)
	quota, used, _ := getUserBillingStats(t, 252)
	assert.Equal(t, 8000, quota)
	assert.Equal(t, 2000, used)
	assert.Zero(t, countTaskBillingEvents(t, task.ID, model.TaskBillingEventSettle))
}

func TestVideoExchangeRateAdjustmentReservesSettlesAndRefundsConsistently(t *testing.T) {
	for _, source := range []string{"wallet_only", "subscription_only"} {
		for _, test := range []struct {
			name        string
			finalAmount float64
			finalQuota  int
			failed      bool
		}{
			{name: "settlement refunds the difference", finalAmount: 3.5, finalQuota: 3500},
			{name: "settlement collects the difference", finalAmount: 10.5, finalQuota: 10500},
			{name: "failure refunds the full adjusted reservation", failed: true},
		} {
			t.Run(source+"/"+test.name, func(t *testing.T) {
				truncate(t)
				ctx := context.Background()
				const userID, tokenID, channelID = 261, 261, 261
				seedUser(t, userID, 20000)
				seedToken(t, tokenID, userID, "video-fx-token", 20000)
				seedChannel(t, channelID)
				if source == "subscription_only" {
					require.NoError(t, model.DB.Create(&model.SubscriptionPlan{Id: 261, Title: "video exchange rate", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, QuotaResetPeriod: model.SubscriptionResetNever}).Error)
					require.NoError(t, model.DB.Create(&model.UserSubscription{Id: 261, UserId: userID, PlanId: 261, AmountTotal: 20000, Status: "active", StartTime: time.Now().Add(-time.Hour).Unix(), EndTime: time.Now().Add(time.Hour).Unix()}).Error)
				}
				price := &relaycommon.TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 1000, ApplyExchangeRate: true, GroupRatio: 1, Seconds: 5}
				upstreamEstimate := 7.0
				_, reservedQuota, clamp, err := price.Calculate(&relaycommon.TaskUsage{Amount: &upstreamEstimate, Currency: "CNY"})
				require.NoError(t, err)
				require.Nil(t, clamp)
				require.Equal(t, 7000, reservedQuota)
				task := makeDurableTask(userID, channelID, tokenID)
				task.Platform = constant.TaskPlatformSeedance
				task.PrivateData.BillingContext.UpstreamPricing = price
				require.NoError(t, task.Insert())
				_, err = ReserveTaskQuotaDurably(ctx, task.ID, reservedQuota, source)
				require.NoError(t, err)
				assert.Equal(t, 13000, getTokenRemainQuota(t, tokenID))
				_, _, err = AcceptTaskSubmissionDurably(task.ID, "video-fx-result", model.TaskStatusQueued, nil)
				require.NoError(t, err)
				if test.failed {
					_, err = MarkTaskRefundPendingDurably(task.ID, model.TaskStatusQueued, model.TaskStatusFailure, "generation failed")
					require.NoError(t, err)
					_, err = RefundTaskQuotaDurably(ctx, task.ID, "generation failed")
					require.NoError(t, err)
					again, refundErr := RefundTaskQuotaDurably(ctx, task.ID, "generation failed")
					require.NoError(t, refundErr)
					assert.False(t, again.Applied)
					assert.Zero(t, again.Task.Quota)
				} else {
					queued := getDurableTask(t, task.ID)
					adaptor := &upstreamUsagePollingAdaptor{
						taskPollingFetchAdaptor: &taskPollingFetchAdaptor{},
						usage:                   &relaycommon.TaskUsage{Amount: &test.finalAmount, Currency: "CNY"},
					}
					var channel model.Channel
					require.NoError(t, model.DB.First(&channel, channelID).Error)
					tasks := map[string]*model.Task{pollingTaskKey(task.Platform, channelID, "video-fx-result"): queued}
					require.NoError(t, updateVideoSingleTask(ctx, adaptor, &channel, task.Platform, "video-fx-result", tasks))
					again, settleErr := SettleTaskQuotaDurably(ctx, task.ID)
					require.NoError(t, settleErr)
					assert.False(t, again.Applied)
					assert.Equal(t, test.finalQuota, again.Task.Quota)
				}
				quota, used, requests := getUserBillingStats(t, userID)
				if source == "wallet_only" {
					assert.Equal(t, 20000-test.finalQuota, quota)
				} else {
					assert.Equal(t, 20000, quota)
					assert.Equal(t, int64(test.finalQuota), getSubscriptionUsed(t, 261))
				}
				assert.Equal(t, test.finalQuota, used)
				assert.Equal(t, 1, requests)
				assert.Equal(t, 20000-test.finalQuota, getTokenRemainQuota(t, tokenID))
				assert.Equal(t, test.finalQuota, getTokenUsedQuota(t, tokenID))
				assert.Equal(t, int64(test.finalQuota), getChannelUsedQuota(t, channelID))
			})
		}
	}
}

func TestVideoExchangeRateAdjustmentRejectsInsufficientPreconsumeQuota(t *testing.T) {
	truncate(t)
	seedUser(t, 262, 2000)
	seedChannel(t, 262)
	price := &relaycommon.TaskPriceSnapshot{USDToCNY: 7, QuotaPerUSD: 1000, ApplyExchangeRate: true, GroupRatio: 1, Seconds: 5}
	upstreamEstimate := 7.0
	_, reservedQuota, clamp, err := price.Calculate(&relaycommon.TaskUsage{Amount: &upstreamEstimate, Currency: "CNY"})
	require.NoError(t, err)
	require.Nil(t, clamp)
	task := makeDurableTask(262, 262, 0)
	task.PrivateData.BillingContext.UpstreamPricing = price
	require.NoError(t, task.Insert())
	_, err = ReserveTaskQuotaDurably(context.Background(), task.ID, reservedQuota, "wallet_only")
	require.ErrorIs(t, err, model.ErrTaskBillingInsufficientUserQuota)
	quota, used, requests := getUserBillingStats(t, 262)
	assert.Equal(t, 2000, quota)
	assert.Zero(t, used)
	assert.Zero(t, requests)
}
