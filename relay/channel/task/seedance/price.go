package seedance

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

type PriceEstimate struct {
	Available   bool                           `json:"estimate_available"`
	Amount      *float64                       `json:"amount,omitempty"`
	Currency    string                         `json:"currency"`
	Approximate bool                           `json:"approximate"`
	Confidence  string                         `json:"confidence,omitempty"`
	Basis       string                         `json:"basis,omitempty"`
	Range       *PriceRange                    `json:"range,omitempty"`
	Snapshot    *relaycommon.TaskPriceSnapshot `json:"-"`
	Quota       int                            `json:"-"`
}

type PriceRange struct {
	Low  *float64 `json:"low"`
	High *float64 `json:"high"`
}

// EstimatePrice reuses the exact normalized submit body and quotes with the
// selected channel's credentials. Only the site's selling price is returned.
func (a *TaskAdaptor) EstimatePrice(c *gin.Context, info *relaycommon.RelayInfo, groupRatio float64) (*PriceEstimate, error) {
	if !IsMiniMaxModel(info.UpstreamModelName) {
		return nil, fmt.Errorf("upstream pricing is only enabled for supported MiniMax models")
	}
	parsed, err := getParsedRequest(c)
	if err != nil || parsed.Video == nil {
		return nil, fmt.Errorf("missing MiniMax request")
	}
	seconds, provided, err := requestedSeconds(parsed.Video)
	if err != nil {
		return nil, err
	}
	defaults := GenerationCapabilitiesForModel(parsed.Capability).Defaults
	if !provided && defaults.Duration != nil {
		seconds = *defaults.Duration
	}
	resolution := defaults.Resolution
	if parsed.Video.Metadata != nil && parsed.Video.Metadata.Resolution != nil {
		resolution = *parsed.Video.Metadata.Resolution
	}
	extra, err := operation_setting.MiniMaxExtraPerSecondCNY(info.OriginModelName, resolution)
	if err != nil {
		return nil, err
	}
	common.OptionMapRWMutex.RLock()
	snapshot := &relaycommon.TaskPriceSnapshot{
		USDToCNY:          operation_setting.USDExchangeRate,
		QuotaPerUSD:       common.QuotaPerUnit,
		ApplyExchangeRate: parsed.Capability.Protocol == ProtocolVideos || parsed.Capability.Protocol == ProtocolLegacyVideo,
		GroupRatio:        groupRatio, Seconds: seconds, ExtraPerSecondCNY: extra,
	}
	common.OptionMapRWMutex.RUnlock()
	body, err := a.BuildRequestBody(c, info)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/video/generations/estimate", body)
	if err != nil {
		return nil, err
	}
	if err = a.BuildRequestHeader(c, request, info); err != nil {
		return nil, err
	}
	client, err := service.GetHttpClientWithProxy(info.ChannelSetting.Proxy)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("upstream price estimate request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream price estimate failed (HTTP %d)", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseBodySize+1))
	if err != nil || len(data) > maximumResponseBodySize {
		return nil, fmt.Errorf("invalid upstream price estimate response")
	}
	var quote PriceEstimate
	if err = common.Unmarshal(data, &quote); err != nil {
		return nil, fmt.Errorf("invalid upstream price estimate response")
	}
	if !quote.Available {
		return &PriceEstimate{Currency: "USD"}, nil
	}
	upstreamCurrency := quote.Currency
	priceUSD, quota, _, err := snapshot.Calculate(&relaycommon.TaskUsage{Amount: quote.Amount, Currency: upstreamCurrency})
	if err != nil {
		return nil, err
	}
	quote.Amount = &priceUSD
	quote.Currency = "USD"
	quote.Quota = quota
	quote.Snapshot = snapshot
	if quote.Range != nil {
		low, _, _, lowErr := snapshot.Calculate(&relaycommon.TaskUsage{Amount: quote.Range.Low, Currency: upstreamCurrency})
		high, highQuota, _, highErr := snapshot.Calculate(&relaycommon.TaskUsage{Amount: quote.Range.High, Currency: upstreamCurrency})
		if lowErr != nil || highErr != nil || low > high {
			return nil, fmt.Errorf("invalid upstream price estimate range")
		}
		quote.Range = &PriceRange{Low: &low, High: &high}
		if highQuota > quote.Quota {
			quote.Quota = highQuota
		}
	}
	if quote.Confidence == "low" && quote.Range == nil {
		return nil, fmt.Errorf("upstream price estimate requires a price range")
	}
	return &quote, nil
}
