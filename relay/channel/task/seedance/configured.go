package seedance

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// validateConfiguredVideoRequest supplies explicit upstream defaults before
// both quoting and submitting. No model-name-specific branches are used.
func validateConfiguredVideoRequest(req *VideoRequest, definition video_setting.Model, metadataFields map[string]struct{}) error {
	c := definition.Capabilities
	if err := validateMediaURLs(req); err != nil {
		return err
	}
	prompt := stringValue(req.Prompt)
	if (!c.Prompt.Supported && prompt != "") || (c.Prompt.Required && prompt == "") {
		return fmt.Errorf("prompt does not match the configured video capability")
	}
	if c.Prompt.MaxLength > 0 && utf8.RuneCountInString(prompt) > c.Prompt.MaxLength {
		return fmt.Errorf("prompt exceeds the configured maximum length")
	}
	seconds, provided, err := requestedSeconds(req)
	if err != nil {
		return err
	}
	if !provided {
		if c.Defaults.Duration == nil {
			return fmt.Errorf("duration is required")
		}
		seconds = *c.Defaults.Duration
	}
	if seconds > relaycommon.MaxTaskDurationSeconds || !c.Durations.Accepts(seconds) {
		return fmt.Errorf("duration does not match the configured video capability")
	}
	secondsText := strconv.Itoa(seconds)
	req.Seconds, req.Duration = &secondsText, nil
	if req.Metadata == nil {
		req.Metadata = &VideoMetadata{}
	}
	req.Metadata.Duration = nil
	resolution := strings.ToLower(strings.TrimSpace(stringValue(req.Metadata.Resolution)))
	if resolution == "" {
		resolution = c.Defaults.Resolution
	}
	if !slices.Contains(c.Resolutions, resolution) {
		return fmt.Errorf("unsupported video resolution %q", resolution)
	}
	req.Metadata.Resolution = &resolution
	ratio := stringValue(req.Metadata.Ratio)
	if ratio == "" {
		ratio = c.Defaults.AspectRatio
	}
	if ratio != "" {
		if !slices.Contains(c.AspectRatios, ratio) {
			return fmt.Errorf("unsupported video aspect ratio %q", ratio)
		}
		req.Metadata.Ratio = &ratio
	}
	allowed := stringSet("resolution", "ratio", "duration")
	counts := map[string]int{"images:image": len(req.Images), "metadata.video_urls:video": len(req.Metadata.VideoURLs), "metadata.audio_urls:audio": len(req.Metadata.AudioURLs)}
	if req.Metadata.VideoURL != nil {
		counts["metadata.video_url:video"] = 1
	}
	if req.Metadata.AudioURL != nil {
		counts["metadata.audio_url:audio"] = 1
	}
	images, videos, audio := countContent(req.Metadata)
	counts["metadata.content:image"], counts["metadata.content:video"], counts["metadata.content:audio"] = images, videos, audio
	for _, media := range c.Media {
		if strings.HasPrefix(media.Field, "metadata.") {
			allowed[strings.TrimPrefix(media.Field, "metadata.")] = struct{}{}
		}
		key := media.Field + ":" + media.Type
		if counts[key] < media.MinItems || counts[key] > media.MaxItems {
			return fmt.Errorf("%s reference count must be between %d and %d", media.Type, media.MinItems, media.MaxItems)
		}
		delete(counts, key)
	}
	for _, count := range counts {
		if count != 0 {
			return fmt.Errorf("reference media is not supported by this video model")
		}
	}
	if c.SupportsAudio {
		allowed["generate_audio"] = struct{}{}
		if req.Metadata.GenerateAudio == nil {
			req.Metadata.GenerateAudio = c.Defaults.GenerateAudio
		}
	}
	if c.SupportsLastFrame {
		allowed["return_last_frame"] = struct{}{}
		if req.Metadata.ReturnLastFrame == nil {
			req.Metadata.ReturnLastFrame = c.Defaults.ReturnLastFrame
		}
	}
	body, err := common.Marshal(req)
	if err != nil {
		return err
	}
	for _, field := range c.AdvancedFields {
		allowed[strings.TrimPrefix(field.Path, "metadata.")] = struct{}{}
		value := gjson.GetBytes(body, field.Path)
		if !value.Exists() && field.DefaultValue != nil {
			body, err = sjson.SetBytes(body, field.Path, field.DefaultValue)
			if err != nil {
				return err
			}
			value = gjson.GetBytes(body, field.Path)
		}
		if !value.Exists() {
			if field.Required {
				return fmt.Errorf("%s is required", field.Name)
			}
			continue
		}
		switch field.Widget {
		case "number":
			if value.Type != gjson.Number || math.IsNaN(value.Float()) || math.IsInf(value.Float(), 0) || value.Float() != math.Trunc(value.Float()) || math.Abs(value.Float()) > 9007199254740991 {
				return fmt.Errorf("%s must be an integer", field.Name)
			}
			if field.Minimum != nil && value.Float() < float64(*field.Minimum) || field.Maximum != nil && value.Float() > float64(*field.Maximum) {
				return fmt.Errorf("%s is outside the configured range", field.Name)
			}
			base := float64(0)
			if field.Minimum != nil {
				base = float64(*field.Minimum)
			}
			if field.Step != nil && math.Mod(value.Float()-base, float64(*field.Step)) != 0 {
				return fmt.Errorf("%s has an invalid step", field.Name)
			}
		case "boolean":
			if value.Type != gjson.True && value.Type != gjson.False {
				return fmt.Errorf("%s must be boolean", field.Name)
			}
		case "select":
			if value.Type != gjson.String || !slices.Contains(field.Options, value.String()) {
				return fmt.Errorf("%s must be one of the configured options", field.Name)
			}
		default:
			if value.Type != gjson.String {
				return fmt.Errorf("%s must be text", field.Name)
			}
		}
	}
	for field := range metadataFields {
		if _, ok := allowed[field]; !ok {
			return fmt.Errorf("metadata field %q is not supported by this video model", field)
		}
	}
	if err := common.Unmarshal(body, req); err != nil {
		return err
	}
	if c.ReferenceStyle != "" {
		if err := normalizeMiniMaxMedia(req); err != nil {
			return err
		}
		for _, reference := range comfyUIReferencePattern.FindAllStringSubmatch(prompt, -1) {
			index, _ := strconv.Atoi(reference[2])
			limit := len(req.Images)
			if reference[1] == "Audio" {
				if c.ReferenceStyle != "picture_audio" {
					return fmt.Errorf("audio reference tags are not supported")
				}
				limit = len(req.Metadata.AudioURLs)
			}
			if index < 1 || index > limit {
				return fmt.Errorf("reference tag does not refer to a supplied asset")
			}
		}
	}
	return nil
}
