package seedance

import "fmt"

// IsMiniMaxModel limits upstream cost billing to the MiniMax capabilities
// explicitly reviewed by this integration, including mapped public aliases.
func IsMiniMaxModel(modelName string) bool {
	capability, ok := CapabilityForModel(modelName)
	if !ok {
		return false
	}
	switch capability.Family {
	case "minimax-h3-ow", "hailuo-h3", "hailuo-2.3", "minimax-h3-context-ir", "minimax-h3-comfyui":
		return true
	default:
		return false
	}
}

// normalizeMiniMaxMedia preserves reference order while converting the legacy
// content and singular URL forms to the documented image/video/audio arrays.
func normalizeMiniMaxMedia(request *VideoRequest) error {
	metadata := request.Metadata
	if metadata == nil {
		return nil
	}
	if metadata.VideoURL != nil {
		if len(metadata.VideoURLs) > 0 {
			return fmt.Errorf("video_url and video_urls cannot both be provided")
		}
		metadata.VideoURLs = []string{*metadata.VideoURL}
		metadata.VideoURL = nil
	}
	if metadata.AudioURL != nil {
		if len(metadata.AudioURLs) > 0 {
			return fmt.Errorf("audio_url and audio_urls cannot both be provided")
		}
		metadata.AudioURLs = []string{*metadata.AudioURL}
		metadata.AudioURL = nil
	}
	if len(metadata.Content) == 0 {
		return nil
	}
	if len(request.Images)+len(metadata.VideoURLs)+len(metadata.AudioURLs) > 0 {
		return fmt.Errorf("metadata.content cannot be combined with other reference media")
	}
	for _, media := range metadata.Content {
		switch media.Type {
		case "image_url":
			request.Images = append(request.Images, media.ImageURL.URL)
		case "video_url":
			metadata.VideoURLs = append(metadata.VideoURLs, media.VideoURL.URL)
		case "audio_url":
			metadata.AudioURLs = append(metadata.AudioURLs, media.AudioURL.URL)
		}
	}
	metadata.Content = nil
	return nil
}
