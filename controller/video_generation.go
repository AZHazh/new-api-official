package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/task/seedance"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/gin-gonic/gin"
)

type videoGenerationModel struct {
	BillingMode       string                          `json:"billing_mode,omitempty"`
	SecondPrices      map[string]float64              `json:"second_prices,omitempty"`
	UpstreamPricing   bool                            `json:"upstream_pricing"`
	ID                string                          `json:"id"`
	Name              string                          `json:"name"`
	Family            string                          `json:"family"`
	Category          string                          `json:"category"`
	Description       string                          `json:"description"`
	Tags              []string                        `json:"tags"`
	Featured          bool                            `json:"featured"`
	IsNew             bool                            `json:"is_new"`
	PriceUSD          *float64                        `json:"price_usd"`
	GroupRatio        float64                         `json:"group_ratio"`
	EstimatedPriceUSD *float64                        `json:"estimated_price_usd"`
	PriceAvailable    bool                            `json:"price_available"`
	Capabilities      seedance.GenerationCapabilities `json:"capabilities"`
}

type videoGenerationCatalog struct {
	Group             string                 `json:"group"`
	Groups            []string               `json:"groups"`
	EstimateIsMaximum bool                   `json:"estimate_is_maximum"`
	Upload            videoGenerationUpload  `json:"upload"`
	Models            []videoGenerationModel `json:"models"`
}

type videoGenerationUpload struct {
	Path             string   `json:"path"`
	MaxBytes         int64    `json:"max_bytes"`
	AcceptedFormats  []string `json:"accepted_formats"`
	TemporaryResults bool     `json:"temporary_results"`
}

type videoGenerationCandidate struct {
	capability seedance.ModelCapability
	groups     map[string]struct{}
	ambiguous  bool
}

func GetVideoGenerationModels(c *gin.Context) {
	identity, ok := requireBrowserSession(c)
	if !ok {
		return
	}
	if err := service.WriteVideoContentCookie(c, identity); err != nil {
		common.ApiError(c, err)
		return
	}

	user, err := model.GetUserCache(identity.UserID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	requestedGroup := strings.TrimSpace(c.Query("group"))
	if requestedGroup == "" {
		requestedGroup = user.Group
	}
	groups, err := videoGenerationGroups(user.Group, requestedGroup)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": err.Error(), "data": nil})
		return
	}
	catalog, err := buildVideoGenerationCatalog(user, requestedGroup, groups)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": catalog})
}

// ListTokenVideoModels returns the public contracts for video models available to
// the calling API key. Channel mappings, credentials and prices stay server-side.
func ListTokenVideoModels(c *gin.Context) {
	groups, err := getModelListGroups(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	user, err := model.GetUserCache(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	requestedGroup := groups.tokenGroup
	if requestedGroup == "" {
		requestedGroup = groups.userGroup
	}
	catalog, err := buildVideoGenerationCatalog(user, requestedGroup, groups.ownerGroups)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	limited := common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled)
	rawLimit, _ := common.GetContextKey(c, constant.ContextKeyTokenModelLimit)
	limit, _ := rawLimit.(map[string]bool)
	type contract struct {
		ID           string                          `json:"id"`
		Capabilities seedance.GenerationCapabilities `json:"capabilities"`
	}
	contracts := make([]contract, 0, len(catalog.Models))
	for _, entry := range catalog.Models {
		if limited && !limit[entry.ID] && !limit[ratio_setting.FormatMatchingModelName(entry.ID)] {
			continue
		}
		contracts = append(contracts, contract{ID: entry.ID, Capabilities: entry.Capabilities})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"models": contracts}})
}

func videoGenerationGroups(userGroup, requestedGroup string) ([]string, error) {
	if requestedGroup == "auto" {
		groups := service.GetUserAutoGroup(userGroup)
		if len(groups) == 0 {
			return nil, fmt.Errorf("no usable automatic groups are configured")
		}
		return groups, nil
	}
	if !service.GroupInUserUsableGroups(userGroup, requestedGroup) {
		return nil, fmt.Errorf("group %s is not available to this user", requestedGroup)
	}
	return []string{requestedGroup}, nil
}

func buildVideoGenerationCatalog(user *model.UserBase, requestedGroup string, groups []string) (*videoGenerationCatalog, error) {
	abilities, err := model.GetAllEnableAbilityWithChannels()
	if err != nil {
		return nil, err
	}
	allowedGroups := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		allowedGroups[group] = struct{}{}
	}
	candidates := make(map[string]*videoGenerationCandidate)
	selectableGroupSet := make(map[string]struct{})
	channels := make(map[int]*model.Channel)
	for _, ability := range abilities {
		if ability.ChannelType == constant.ChannelTypeSunoAPI {
			continue
		}
		_, configured := video_setting.Get(ability.Model)
		if ability.ChannelType != constant.ChannelTypeSeedance && !configured {
			continue
		}
		channel, cached := channels[ability.ChannelId]
		if !cached {
			channel, err = model.CacheGetChannel(ability.ChannelId)
			if err != nil {
				channels[ability.ChannelId] = nil
				continue
			}
			channels[ability.ChannelId] = channel
		}
		if channel == nil || channel.Status != common.ChannelStatusEnabled {
			continue
		}
		mappedModel, mappingErr := seedance.ResolveMappedModel(ability.Model, channel.GetModelMapping())
		if mappingErr != nil {
			continue
		}
		capability, supported := seedance.ResolveChannelVideoCapability(ability.Model, mappedModel, channel.GetSetting())
		if supported && capability.Protocol == seedance.ProtocolMiniMaxNative && ability.ChannelType != constant.ChannelTypeMiniMax {
			continue
		}
		if !supported || capability.Protocol == seedance.ProtocolContextIR {
			continue
		}
		if service.GroupInUserUsableGroups(user.Group, ability.Group) {
			selectableGroupSet[ability.Group] = struct{}{}
		}
		if _, ok := allowedGroups[ability.Group]; !ok {
			continue
		}
		candidate, exists := candidates[ability.Model]
		if !exists {
			candidates[ability.Model] = &videoGenerationCandidate{
				capability: capability,
				groups:     map[string]struct{}{ability.Group: {}},
			}
			continue
		}
		candidate.groups[ability.Group] = struct{}{}
		if !reflect.DeepEqual(
			seedance.GenerationCapabilitiesForModel(candidate.capability),
			seedance.GenerationCapabilitiesForModel(capability),
		) {
			candidate.ambiguous = true
		}
	}
	selectableGroups := make([]string, 0, len(selectableGroupSet)+1)
	for group := range selectableGroupSet {
		selectableGroups = append(selectableGroups, group)
	}
	sort.Strings(selectableGroups)
	for _, autoGroup := range service.GetUserAutoGroup(user.Group) {
		if _, ok := selectableGroupSet[autoGroup]; ok {
			selectableGroups = append(selectableGroups, "auto")
			break
		}
	}

	models := make([]videoGenerationModel, 0, len(candidates))
	for publicModel, candidate := range candidates {
		if candidate.ambiguous {
			continue
		}
		groupRatio := 0.0
		for group := range candidate.groups {
			ratio := service.GetUserGroupRatio(user.Group, group)
			if ratio > groupRatio && !math.IsNaN(ratio) && !math.IsInf(ratio, 0) {
				groupRatio = ratio
			}
		}
		price, priceAvailable := ratio_setting.GetModelPrice(publicModel, false)
		if !priceAvailable {
			price, priceAvailable = ratio_setting.GetDefaultModelPriceMap()[publicModel]
		}
		priceAvailable = priceAvailable && price > 0 && groupRatio > 0 && !math.IsNaN(price) && !math.IsInf(price, 0)
		upstreamPricing := candidate.capability.Configured == nil && seedance.IsMiniMaxModel(candidate.capability.Name)
		if upstreamPricing {
			priceAvailable = false
		}
		var pricePointer, estimatedPointer *float64
		if priceAvailable {
			priceCopy := price
			estimated := price * groupRatio
			if !math.IsNaN(estimated) && !math.IsInf(estimated, 0) && estimated > 0 {
				pricePointer = &priceCopy
				estimatedPointer = &estimated
			} else {
				priceAvailable = false
			}
		}
		category, description := videoGenerationPresentation(candidate.capability)
		tags := []string{candidate.capability.Family, string(candidate.capability.Kind)}
		if strings.Contains(candidate.capability.Name, "global") {
			tags = append(tags, "global")
		}
		models = append(models, videoGenerationModel{
			UpstreamPricing:   upstreamPricing,
			ID:                publicModel,
			Name:              publicModel,
			Family:            candidate.capability.Family,
			Category:          category,
			Description:       description,
			Tags:              tags,
			Featured:          isFeaturedVideoModel(candidate.capability.Name),
			IsNew:             isNewVideoModel(candidate.capability.Family),
			PriceUSD:          pricePointer,
			GroupRatio:        groupRatio,
			EstimatedPriceUSD: estimatedPointer,
			PriceAvailable:    priceAvailable,
			Capabilities:      seedance.GenerationCapabilitiesForModel(candidate.capability),
		})
		if configured := candidate.capability.Configured; configured != nil && configured.BillingMode == video_setting.BillingPerSecond {
			entry := &models[len(models)-1]
			entry.BillingMode = video_setting.BillingPerSecond
			entry.SecondPrices = configured.SecondPrices
			entry.PriceAvailable = true
		}
	}
	sort.Slice(models, func(i, j int) bool {
		if models[i].Featured != models[j].Featured {
			return models[i].Featured
		}
		if models[i].IsNew != models[j].IsNew {
			return models[i].IsNew
		}
		return models[i].ID < models[j].ID
	})
	return &videoGenerationCatalog{
		Group:             requestedGroup,
		Groups:            selectableGroups,
		EstimateIsMaximum: requestedGroup == "auto",
		Upload: videoGenerationUpload{
			Path:             "/pg/files/upload",
			MaxBytes:         seedance.MaxUploadBytes,
			AcceptedFormats:  []string{"jpg", "jpeg", "png", "webp", "mp3", "wav", "flac", "mp4", "avi", "mov", "mkv"},
			TemporaryResults: true,
		},
		Models: models,
	}, nil
}

func videoGenerationPresentation(capability seedance.ModelCapability) (string, string) {
	switch capability.Kind {
	case seedance.TaskKindText:
		return "video_generation", "Text to video"
	case seedance.TaskKindImage:
		return "video_generation", "Image to video"
	case seedance.TaskKindMulti:
		return "video_generation", "Multimodal video generation"
	case seedance.TaskKindReference, seedance.TaskKindElements:
		return "video_generation", "Reference images to video"
	case seedance.TaskKindStartEnd:
		return "video_generation", "Start and end frames to video"
	case seedance.TaskKindMidjourneyVideo:
		return "video_generation", "Midjourney image to video"
	case seedance.TaskKindVideo, seedance.TaskKindEdit, seedance.TaskKindMotion:
		return "video_processing", "Video transformation"
	case seedance.TaskKindUpscale:
		return "video_processing", "Video upscaling"
	case seedance.TaskKindDraftEnhance:
		return "video_workflow", "Enhance a generated video draft"
	case seedance.TaskKindLipIdentify, seedance.TaskKindLipTTS, seedance.TaskKindLipVideo:
		return "video_workflow", "Lip sync workflow"
	case seedance.TaskKindShortPlay:
		return "video_generation", "Script to short video"
	default:
		return "video_generation", "Video generation"
	}
}

func isFeaturedVideoModel(modelName string) bool {
	switch modelName {
	case "seedance-2.0-fast-multi", "seedance-2.0-global-fast-multi", "seedance-2.5-standard-multi", "seedance-2.5-global-standard-multi", "midjourney-video":
		return true
	default:
		return false
	}
}

func isNewVideoModel(family string) bool {
	switch family {
	case "seedance-2.5", "hailuo-h3", "flux-3-video", "minimax-h3-ow", "vidu-q3":
		return true
	default:
		return false
	}
}

func normalizeDashboardVideoGenerationRequest(body []byte, modelMapping string) ([]byte, seedance.ModelCapability, error) {
	var request map[string]json.RawMessage
	if err := common.Unmarshal(body, &request); err != nil || request == nil {
		return nil, seedance.ModelCapability{}, fmt.Errorf("request must be a JSON object")
	}
	var modelName string
	if rawModel, exists := request["model"]; exists {
		if err := common.Unmarshal(rawModel, &modelName); err != nil {
			return nil, seedance.ModelCapability{}, fmt.Errorf("model must be a string")
		}
	}
	modelName = strings.TrimSpace(modelName)
	mappedModel, err := seedance.ResolveMappedModel(modelName, modelMapping)
	if err != nil {
		return nil, seedance.ModelCapability{}, err
	}
	capability, ok := seedance.ResolveModelCapability(modelName, mappedModel)
	if !ok || capability.Protocol == seedance.ProtocolContextIR {
		return nil, seedance.ModelCapability{}, fmt.Errorf("model is not a supported video-output model")
	}
	delete(request, "group")
	normalizedBody, err := common.Marshal(request)
	if err != nil {
		return nil, seedance.ModelCapability{}, err
	}
	return normalizedBody, capability, nil
}

// SubmitVideoGeneration provides dashboard-session access to the existing
// Seedance task relay. It removes the dashboard-only group selector before
// validation and creates an in-memory token context without exposing an API key.
func SubmitVideoGeneration(c *gin.Context) {
	handleSessionVideoGeneration(c, false)
}

func EstimateSessionVideoGeneration(c *gin.Context) {
	handleSessionVideoGeneration(c, true)
}

func handleSessionVideoGeneration(c *gin.Context, estimate bool) {
	c.Set("video_session_request", true)
	identity, ok := requireBrowserSession(c)
	if !ok {
		return
	}
	if err := service.WriteVideoContentCookie(c, identity); err != nil {
		common.ApiError(c, err)
		return
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	body, err := storage.Bytes()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	normalizedBody, capability, err := normalizeDashboardVideoGenerationRequest(body, c.GetString("model_mapping"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	replacement, err := common.CreateBodyStorage(normalizedBody)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	_ = storage.Close()
	c.Set(common.KeyBodyStorage, replacement)
	c.Request.Body = io.NopCloser(replacement)
	c.Request.ContentLength = int64(len(normalizedBody))

	usingGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	userID := c.GetInt("id")
	temporaryToken := &model.Token{
		UserId:         userID,
		Name:           "video-generation-session",
		Group:          usingGroup,
		UnlimitedQuota: true,
	}
	if err = middleware.SetupContextForToken(c, temporaryToken); err != nil {
		return
	}
	if capability.Protocol == seedance.ProtocolMidjourneyVideo {
		c.Request.URL.Path = "/v1/midjourney/generations/video"
		c.Set("relay_mode", relayconstant.RelayModeSeedanceMidjourneyVideoSubmit)
	} else {
		c.Request.URL.Path = "/v1/videos"
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
	}
	if estimate {
		EstimateVideoGeneration(c)
	} else {
		RelayTask(c)
	}
}

// EstimateVideoGeneration performs validation and channel model mapping without
// creating a task or touching balances. Client-supplied prices are never used.
func EstimateVideoGeneration(c *gin.Context) {
	info, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	info.InitChannelMeta(c)
	adaptor := &seedance.TaskAdaptor{}
	adaptor.Init(info)
	if taskErr := adaptor.ValidateRequestAndSetAction(c, info); taskErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": taskErr.Message})
		return
	}
	info.UpstreamModelName = info.OriginModelName
	if err = helper.ModelMappedHelper(c, info, nil); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	groupRatio := helper.HandleGroupRatio(c, info)
	var quote *seedance.PriceEstimate
	if info.VideoModel != nil {
		if info.ChannelType == constant.ChannelTypeSunoAPI {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Suno channels do not support video tasks"})
			return
		}
		if info.VideoModel.Protocol == video_setting.ProtocolMiniMax && info.ChannelType != constant.ChannelTypeMiniMax {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "MiniMax native video requires a MiniMax channel"})
			return
		}
	}
	if info.VideoModel != nil && info.VideoModel.BillingMode == video_setting.BillingPerSecond {
		quote, err = adaptor.EstimateSecondPrice(c, info, groupRatio.GroupRatio)
	} else if info.VideoModel == nil && info.ChannelType == constant.ChannelTypeSeedance && seedance.IsMiniMaxModel(info.UpstreamModelName) {
		quote, err = adaptor.EstimatePrice(c, info, groupRatio.GroupRatio)
	} else {
		price, priceErr := helper.ModelPriceHelperPerCall(c, info)
		if priceErr != nil || !price.UsePrice {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "video price is not configured"})
			return
		}
		amount := float64(price.Quota) / common.QuotaPerUnit
		quote = &seedance.PriceEstimate{Available: true, Amount: &amount, ReservedAmount: &amount, Currency: "USD", Basis: "fixed", Group: info.UsingGroup}
	}
	if err != nil {
		status := http.StatusBadGateway
		if info.VideoModel != nil && info.VideoModel.BillingMode == video_setting.BillingPerSecond {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": quote})
}
