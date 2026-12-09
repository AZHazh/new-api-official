package controller

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/task/seedance"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/gin-gonic/gin"
)

func GetVideoModelConfig(c *gin.Context) {
	catalog, err := model.GetVideoModelCatalog()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	templates := map[string]video_setting.Model{}
	for _, capability := range seedance.VideoModelCatalog {
		if capability.Protocol != seedance.ProtocolVideos && capability.Protocol != seedance.ProtocolLegacyVideo {
			continue
		}
		definition := video_setting.Model{Protocol: string(capability.Protocol), Capabilities: seedance.GenerationCapabilitiesForModel(capability)}
		definition.Capabilities.Durations.SmartValue = nil
		if video_setting.ValidateModel(definition, relaycommon.MaxTaskDurationSeconds) == nil {
			templates[capability.Name] = definition
		}
	}
	duration := 6
	templates["minimax-native"] = video_setting.Model{Protocol: video_setting.ProtocolMiniMax, Capabilities: video_setting.Capabilities{
		Prompt:       video_setting.PromptCapability{Supported: true, Required: true, MaxLength: 20480},
		Media:        []video_setting.MediaCapability{{Type: "image", Field: "images", Role: "reference", MaxItems: 1}},
		Durations:    video_setting.DurationCapability{Supported: true, Values: []int{6, 10}},
		Resolutions:  []string{"768p", "1080p"},
		Defaults:     video_setting.Defaults{Duration: &duration, Resolution: "768p"},
		AspectRatios: []string{}, BatchSizes: []int{}, AdvancedFields: []video_setting.AdvancedField{}, Requirements: []string{},
	}}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": catalog, "templates": templates})
}

// UpdateModelPricing saves related pricing options in one database transaction.
func UpdateModelPricing(c *gin.Context) {
	var values map[string]string
	if err := common.DecodeJson(c.Request.Body, &values); err != nil {
		c.JSON(400, gin.H{"success": false, "message": err.Error()})
		return
	}
	allowed := map[string]bool{"ModelPrice": true, "ModelRatio": true, "CompletionRatio": true, "CacheRatio": true, "CreateCacheRatio": true, "ImageRatio": true, "AudioRatio": true, "AudioCompletionRatio": true, "ExposeRatioEnabled": true, "billing_setting.billing_mode": true, "billing_setting.billing_expr": true, video_setting.OptionKey: true}
	for key, value := range values {
		if !allowed[key] {
			c.JSON(400, gin.H{"success": false, "message": "unsupported model pricing option"})
			return
		}
		if strings.HasPrefix(key, "billing_setting.") || key == video_setting.OptionKey || key == "ExposeRatioEnabled" {
			continue
		}
		var ratios map[string]float64
		if err := common.UnmarshalJsonStr(value, &ratios); err != nil {
			c.JSON(400, gin.H{"success": false, "message": err.Error()})
			return
		}
		for _, ratio := range ratios {
			if ratio < 0 || math.IsInf(ratio, 0) || math.IsNaN(ratio) {
				c.JSON(400, gin.H{"success": false, "message": "invalid model price or ratio"})
				return
			}
		}
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		status := 400
		if errors.Is(err, model.ErrVideoConfigConflict) {
			status = 409
		}
		c.JSON(status, gin.H{"success": false, "message": err.Error()})
		return
	}
	model.InvalidatePricingCache()
	recordManageAudit(c, "model_pricing.update", map[string]interface{}{"option_count": len(values)})
	c.JSON(200, gin.H{"success": true})
}

func UpdateVideoModelConfig(c *gin.Context) {
	var catalog video_setting.Catalog
	if err := common.DecodeJson(c.Request.Body, &catalog); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	if err := video_setting.Validate(catalog, relaycommon.MaxTaskDurationSeconds); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	encoded, err := common.Marshal(catalog)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err = model.UpdateOption(video_setting.OptionKey, string(encoded)); err != nil {
		if errors.Is(err, model.ErrVideoConfigConflict) {
			c.JSON(http.StatusConflict, gin.H{"success": false, "message": err.Error()})
			return
		}
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "video_model_config.update", map[string]interface{}{"previous_version": catalog.Version})
	catalog.Version++
	c.JSON(http.StatusOK, gin.H{"success": true, "data": catalog})
}
