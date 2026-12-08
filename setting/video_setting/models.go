package video_setting

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/tidwall/gjson"
)

const (
	OptionKey        = "video_setting.models"
	BillingPerSecond = "per_second"
	ProtocolVideos   = "videos"
	ProtocolLegacy   = "legacy_video"
	ProtocolMiniMax  = "minimax_native"
	ProtocolInherit  = "inherit"
)

type PromptCapability struct {
	Supported bool `json:"supported"`
	Required  bool `json:"required"`
	MaxLength int  `json:"max_length"`
}

type MediaCapability struct {
	Type              string `json:"type"`
	Field             string `json:"field"`
	Role              string `json:"role,omitempty"`
	MinItems          int    `json:"min_items"`
	MaxItems          int    `json:"max_items"`
	Accept            string `json:"accept,omitempty"`
	MaxSizeBytes      int64  `json:"max_size_bytes,omitempty"`
	MaxTotalSizeBytes int64  `json:"max_total_size_bytes,omitempty"`
}

type DurationCapability struct {
	Supported  bool  `json:"supported"`
	Min        int   `json:"min,omitempty"`
	Max        int   `json:"max,omitempty"`
	Step       int   `json:"step,omitempty"`
	Values     []int `json:"values"`
	SmartValue *int  `json:"smart_value,omitempty"`
}

func (d DurationCapability) Accepts(seconds int) bool {
	if !d.Supported || seconds <= 0 {
		return false
	}
	if len(d.Values) > 0 {
		return slices.Contains(d.Values, seconds)
	}
	if seconds < d.Min || seconds > d.Max {
		return false
	}
	return d.Step <= 1 || (seconds-d.Min)%d.Step == 0
}

type Defaults struct {
	Duration        *int   `json:"duration,omitempty"`
	AspectRatio     string `json:"aspect_ratio,omitempty"`
	Resolution      string `json:"resolution,omitempty"`
	GenerateAudio   *bool  `json:"generate_audio,omitempty"`
	ReturnLastFrame *bool  `json:"return_last_frame,omitempty"`
	BatchSize       *int   `json:"batch_size,omitempty"`
}

type AdvancedField struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Widget       string   `json:"widget"`
	Required     bool     `json:"required"`
	Options      []string `json:"options,omitempty"`
	Minimum      *int64   `json:"minimum,omitempty"`
	Maximum      *int64   `json:"maximum,omitempty"`
	Step         *int64   `json:"step,omitempty"`
	DefaultValue any      `json:"default_value,omitempty"`
	Pattern      string   `json:"pattern,omitempty"`
}

type Capabilities struct {
	Prompt            PromptCapability   `json:"prompt"`
	Media             []MediaCapability  `json:"media"`
	AspectRatios      []string           `json:"aspect_ratios"`
	Resolutions       []string           `json:"resolutions"`
	Durations         DurationCapability `json:"durations"`
	Defaults          Defaults           `json:"defaults"`
	SupportsAudio     bool               `json:"supports_audio"`
	SupportsLastFrame bool               `json:"supports_last_frame"`
	BatchSizes        []int              `json:"batch_sizes"`
	AdvancedFields    []AdvancedField    `json:"advanced_fields"`
	Requirements      []string           `json:"requirements"`
	ReferenceStyle    string             `json:"reference_style,omitempty"`
}

// Model is an explicit, administrator-owned video contract. Prices refer to
// public model names; the request adapter resolves mapped upstream names.
type Model struct {
	Protocol     string             `json:"protocol"`
	Capabilities Capabilities       `json:"capabilities"`
	BillingMode  string             `json:"billing_mode,omitempty"`
	SecondPrices map[string]float64 `json:"second_prices,omitempty"`
}

type Catalog struct {
	Version int64            `json:"version"`
	Models  map[string]Model `json:"models"`
}

var current atomic.Pointer[Catalog]

func init() {
	current.Store(&Catalog{Models: map[string]Model{}})
	config.GlobalConfig.Register("video_setting", &struct {
		Models string `json:"models"`
	}{Models: `{"version":0,"models":{}}`})
}

// Load replaces the immutable snapshot, including during periodic option sync.
func Load(raw string) error {
	var next Catalog
	if err := common.UnmarshalJsonStr(raw, &next); err != nil {
		return err
	}
	if next.Models == nil {
		next.Models = map[string]Model{}
	}
	for {
		previous := current.Load()
		if next.Version < previous.Version {
			return nil
		}
		if current.CompareAndSwap(previous, &next) {
			break
		}
	}
	return nil
}

func Snapshot() Catalog { return *current.Load() }

func Get(name string) (Model, bool) {
	value, ok := current.Load().Models[name]
	return value, ok
}

func IsPerSecond(name string) bool {
	value, ok := Get(name)
	return ok && value.BillingMode == BillingPerSecond
}

// Validate is also called by option writes, so JSON imports cannot bypass the
// rules enforced by the video configuration editor.
func Validate(catalog Catalog, maxDuration int) error {
	if catalog.Version < 0 {
		return fmt.Errorf("invalid video configuration version")
	}
	for name, model := range catalog.Models {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(name) != name {
			return fmt.Errorf("invalid video model name %q", name)
		}
		if err := ValidateModel(model, maxDuration); err != nil {
			return fmt.Errorf("video model %s: %w", name, err)
		}
	}
	return nil
}

func ValidateModel(model Model, maxDuration int) error {
	if !slices.Contains([]string{ProtocolVideos, ProtocolLegacy, ProtocolMiniMax, ProtocolInherit}, model.Protocol) {
		return fmt.Errorf("unsupported video protocol %q", model.Protocol)
	}
	if model.BillingMode != "" && model.BillingMode != BillingPerSecond {
		return fmt.Errorf("unsupported video billing mode")
	}
	c := model.Capabilities
	if c.Prompt.MaxLength < 0 || c.Prompt.MaxLength > 1_000_000 || (c.Prompt.Required && !c.Prompt.Supported) {
		return fmt.Errorf("invalid prompt capability")
	}
	if !c.Durations.Supported || c.Defaults.Duration == nil || !c.Durations.Accepts(*c.Defaults.Duration) {
		return fmt.Errorf("a valid explicit default duration is required")
	}
	if c.Durations.SmartValue != nil {
		return fmt.Errorf("automatic video duration is not supported")
	}
	if c.Durations.Min < 0 || c.Durations.Max > maxDuration || c.Durations.Step < 0 {
		return fmt.Errorf("duration limits are invalid")
	}
	if len(c.Durations.Values) == 0 && (c.Durations.Min <= 0 || c.Durations.Max < c.Durations.Min) {
		return fmt.Errorf("invalid duration range")
	}
	for _, seconds := range c.Durations.Values {
		if seconds <= 0 || seconds > maxDuration {
			return fmt.Errorf("duration exceeds the supported limit")
		}
	}
	if !slices.Contains(c.Resolutions, c.Defaults.Resolution) || c.Defaults.Resolution == "" {
		return fmt.Errorf("a valid default resolution is required")
	}
	seen := map[string]bool{}
	for _, resolution := range c.Resolutions {
		if resolution != strings.TrimSpace(resolution) || resolution != strings.ToLower(resolution) || resolution == "" || seen[resolution] {
			return fmt.Errorf("resolutions must be unique normalized values")
		}
		seen[resolution] = true
	}
	if c.Defaults.AspectRatio != "" && !slices.Contains(c.AspectRatios, c.Defaults.AspectRatio) {
		return fmt.Errorf("invalid default aspect ratio")
	}
	if len(c.BatchSizes) > 0 && (len(c.BatchSizes) != 1 || c.BatchSizes[0] != 1) {
		return fmt.Errorf("native video batches are not supported")
	}
	if c.Defaults.BatchSize != nil && *c.Defaults.BatchSize != 1 {
		return fmt.Errorf("native video batches are not supported")
	}
	mediaFields := map[string]string{"images": "image", "metadata.video_url": "video", "metadata.video_urls": "video", "metadata.audio_url": "audio", "metadata.audio_urls": "audio", "metadata.content": "content"}
	seenMedia := map[string]bool{}
	for _, media := range c.Media {
		kind, ok := mediaFields[media.Field]
		if !ok || (kind != "content" && kind != media.Type) || !slices.Contains([]string{"image", "video", "audio"}, media.Type) || media.MinItems < 0 || media.MaxItems < media.MinItems || media.MaxItems > 100 || media.MaxSizeBytes < 0 || media.MaxTotalSizeBytes < 0 {
			return fmt.Errorf("invalid reference media capability")
		}
		if (media.Field == "metadata.video_url" || media.Field == "metadata.audio_url") && media.MaxItems > 1 {
			return fmt.Errorf("singular reference fields support at most one item")
		}
		key := media.Type + ":" + media.Field
		if seenMedia[key] {
			return fmt.Errorf("duplicate reference media capability")
		}
		seenMedia[key] = true
	}
	if c.ReferenceStyle != "" && c.ReferenceStyle != "picture" && c.ReferenceStyle != "picture_audio" {
		return fmt.Errorf("unsupported reference style")
	}
	seenPaths := map[string]bool{}
	for _, field := range c.AdvancedFields {
		if !slices.Contains([]string{"metadata.seed", "metadata.negative_prompt", "metadata.prompt_extend", "metadata.safety_tolerance", "metadata.generate_audio", "metadata.return_last_frame"}, field.Path) {
			return fmt.Errorf("unsupported advanced field %q", field.Path)
		}
		if !slices.Contains([]string{"number", "text", "select", "boolean"}, field.Widget) || (field.Minimum != nil && field.Maximum != nil && *field.Minimum > *field.Maximum) || (field.Step != nil && *field.Step <= 0) || field.Pattern != "" {
			return fmt.Errorf("invalid advanced field")
		}
		if seenPaths[field.Path] || strings.TrimSpace(field.Name) == "" {
			return fmt.Errorf("advanced fields require unique paths and a name")
		}
		seenPaths[field.Path] = true
		switch field.Path {
		case "metadata.seed", "metadata.safety_tolerance":
			if field.Widget != "number" {
				return fmt.Errorf("%s requires an integer widget", field.Path)
			}
		case "metadata.negative_prompt":
			if field.Widget != "text" && field.Widget != "select" {
				return fmt.Errorf("%s requires a text widget", field.Path)
			}
		default:
			if field.Widget != "boolean" {
				return fmt.Errorf("%s requires a boolean widget", field.Path)
			}
		}
		if field.Widget == "select" && len(field.Options) == 0 {
			return fmt.Errorf("select fields require options")
		}
		if field.DefaultValue != nil {
			raw, err := common.Marshal(field.DefaultValue)
			if err != nil {
				return fmt.Errorf("invalid advanced field default")
			}
			v := gjson.ParseBytes(raw)
			switch field.Widget {
			case "number":
				n := v.Float()
				if v.Type != gjson.Number || math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || math.Abs(n) > 9007199254740991 || (field.Minimum != nil && n < float64(*field.Minimum)) || (field.Maximum != nil && n > float64(*field.Maximum)) {
					return fmt.Errorf("invalid numeric field default")
				}
				base := float64(0)
				if field.Minimum != nil {
					base = float64(*field.Minimum)
				}
				if field.Step != nil && math.Mod(n-base, float64(*field.Step)) != 0 {
					return fmt.Errorf("invalid field default step")
				}
			case "boolean":
				if v.Type != gjson.True && v.Type != gjson.False {
					return fmt.Errorf("invalid boolean field default")
				}
			default:
				if v.Type != gjson.String || (field.Widget == "select" && !slices.Contains(field.Options, v.String())) {
					return fmt.Errorf("invalid text field default")
				}
			}
		}
	}
	if model.Protocol == ProtocolMiniMax {
		for _, media := range c.Media {
			if media.Field != "images" || media.MaxItems > 1 {
				return fmt.Errorf("MiniMax native supports at most one first-frame image")
			}
		}
		if c.SupportsAudio || c.SupportsLastFrame || len(c.AdvancedFields) > 0 {
			return fmt.Errorf("unsupported MiniMax native capability")
		}
	}
	for resolution, price := range model.SecondPrices {
		if !seen[resolution] || price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			return fmt.Errorf("invalid per-second price for %s", resolution)
		}
	}
	if model.BillingMode == BillingPerSecond {
		for _, resolution := range c.Resolutions {
			if model.SecondPrices[resolution] <= 0 {
				return fmt.Errorf("missing per-second price for %s", resolution)
			}
		}
	}
	return nil
}
