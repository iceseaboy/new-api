package ali

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

const happyWanMaxSeconds = 45

func isHappyWanResolution(s string) bool { return s == "480P" || s == "720P" || s == "1080P" }

type happyWanInput struct {
	Prompt string          `json:"prompt,omitempty"`
	Media  []AliVideoMedia `json:"media,omitempty"`
}

type happyWanParameters struct {
	ReferenceTaskType string `json:"reference_task_type,omitempty"`
	Resolution        string `json:"resolution,omitempty"`
	Ratio             string `json:"ratio,omitempty"`
	Duration          *int   `json:"duration,omitempty"`
	Audio             *bool  `json:"audio,omitempty"`
	Watermark         *bool  `json:"watermark,omitempty"`
	ReturnLastFrame   *bool  `json:"return_last_frame,omitempty"`
	OutputFormat      string `json:"output_format,omitempty"`
}

type happyWanRequest struct {
	Model      string             `json:"model"`
	Input      happyWanInput      `json:"input"`
	Parameters happyWanParameters `json:"parameters"`
}

func parseHappyWanRequest(c *gin.Context, info *relaycommon.RelayInfo) (*happyWanRequest, error) {
	var fields map[string]json.RawMessage
	if err := common.UnmarshalBodyReusable(c, &fields); err != nil {
		return nil, err
	}
	var modelName string
	if err := common.Unmarshal(fields["model"], &modelName); err != nil || modelName == "" {
		return nil, fmt.Errorf("model is required")
	}
	if raw := fields["metadata"]; len(raw) > 0 {
		// Multipart clients may send metadata as a JSON string.
		if raw[0] == '"' {
			var encoded string
			if err := common.Unmarshal(raw, &encoded); err != nil {
				return nil, err
			}
			raw = []byte(encoded)
		}
		var meta map[string]json.RawMessage
		if err := common.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("invalid metadata: %w", err)
		}
		if _, ok := meta["model"]; ok {
			return nil, fmt.Errorf("metadata cannot override model")
		}
		delete(fields, "metadata")
		maps.Copy(fields, meta)
	}
	// Support both the native input/parameters objects and the gateway's flat fields.
	// A nested field wins over its flat alias.
	var normalized struct {
		happyWanInput
		happyWanParameters
		Image          string   `json:"image"`
		Images         []string `json:"images"`
		InputReference string   `json:"input_reference"`
		Size           string   `json:"size"`
	}
	for _, key := range []string{"input", "parameters"} {
		if raw := fields[key]; len(raw) > 0 {
			var nested map[string]json.RawMessage
			if err := common.Unmarshal(raw, &nested); err != nil {
				return nil, fmt.Errorf("invalid %s: %w", key, err)
			}
			delete(fields, key)
			maps.Copy(fields, nested)
		}
	}
	duration := -1
	raw := fields["duration"]
	if len(raw) == 0 {
		raw = fields["seconds"]
	}
	if len(raw) > 0 {
		var number json.Number
		if err := common.Unmarshal(raw, &number); err != nil {
			return nil, fmt.Errorf("duration must be an integer")
		}
		var err error
		duration, err = strconv.Atoi(string(number))
		if err != nil || (duration != -1 && (duration < 2 || duration > happyWanMaxSeconds)) {
			return nil, fmt.Errorf("duration must be -1 or between 2 and 45 seconds")
		}
	}
	delete(fields, "duration")
	body, err := common.Marshal(fields)
	if err != nil {
		return nil, err
	}
	if err := common.Unmarshal(body, &normalized); err != nil {
		return nil, err
	}
	req := &happyWanRequest{Model: constant.HappyWanModel, Input: normalized.happyWanInput, Parameters: normalized.happyWanParameters}
	p := &req.Parameters
	p.Duration = &duration
	p.Resolution = strings.ToUpper(firstNonEmpty(p.Resolution, normalized.Size, "1080P"))
	if !isHappyWanResolution(p.Resolution) {
		resolution, err := sizeToResolution(strings.ReplaceAll(p.Resolution, "X", "*"))
		if err != nil {
			return nil, fmt.Errorf("unsupported HappyWan resolution")
		}
		p.Resolution = resolution
	}
	if len(req.Input.Media) == 0 {
		images := normalized.Images
		if len(images) == 0 {
			if image := firstNonEmpty(normalized.Image, normalized.InputReference); image != "" {
				images = []string{image}
			}
		}
		if len(images) > 2 {
			return nil, fmt.Errorf("use media with reference_image for more than two images")
		}
		for i, url := range images {
			req.Input.Media = append(req.Input.Media, AliVideoMedia{Type: []string{"first_frame", "last_frame"}[i], URL: url})
		}
	}
	if strings.TrimSpace(req.Input.Prompt) == "" && len(req.Input.Media) == 0 {
		return nil, fmt.Errorf("prompt or media is required")
	}
	counts := map[string]int{}
	for _, m := range req.Input.Media {
		limit := 0
		switch m.Type {
		case "first_frame", "last_frame":
			limit = 1
		case "reference_image":
			limit = 50
		case "reference_video", "reference_audio":
			limit = 10
		default:
			return nil, fmt.Errorf("unsupported HappyWan media type %q", m.Type)
		}
		counts[m.Type]++
		if strings.TrimSpace(m.URL) == "" || counts[m.Type] > limit {
			return nil, fmt.Errorf("invalid or too many %s media items", m.Type)
		}
	}
	frames := counts["first_frame"] + counts["last_frame"]
	if frames > 0 && frames != len(req.Input.Media) {
		return nil, fmt.Errorf("frames and reference media cannot be combined")
	}
	switch p.Ratio {
	case "", "adaptive", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16":
	default:
		return nil, fmt.Errorf("unsupported HappyWan ratio")
	}
	if (frames > 0 || p.ReferenceTaskType == "edit" || p.ReferenceTaskType == "extend") && p.Ratio != "" && p.Ratio != "adaptive" {
		return nil, fmt.Errorf("this task requires adaptive ratio")
	}
	switch p.ReferenceTaskType {
	case "", "auto":
	case "reference":
		if len(req.Input.Media) == 0 || frames > 0 {
			return nil, fmt.Errorf("reference requires reference media")
		}
	case "edit":
		if counts["reference_video"] == 0 || duration != -1 {
			return nil, fmt.Errorf("edit requires a reference video and smart duration")
		}
	case "extend":
		if counts["reference_video"] == 0 || counts["reference_video"] != len(req.Input.Media) {
			return nil, fmt.Errorf("extend accepts only reference videos")
		}
	default:
		return nil, fmt.Errorf("unsupported reference_task_type")
	}
	if p.OutputFormat != "" && p.OutputFormat != "mp4" && p.OutputFormat != "mov" {
		return nil, fmt.Errorf("output_format must be mp4 or mov")
	}
	switch {
	case frames == 2:
		info.Action = constant.TaskActionFirstTailToVideo
	case frames == 1:
		info.Action = constant.TaskActionImageToVideo
	case len(req.Input.Media) > 0:
		info.Action = constant.TaskActionReferenceToVideo
	default:
		info.Action = constant.TaskActionTextToVideo
	}
	c.Set(string(constant.ContextKeyTaskVideoHasInput), counts["reference_video"] > 0)
	return req, nil
}

// Reference video lengths and smart output duration are first known at completion.
func (a *TaskAdaptor) ExtractUsageFactsValidated(c *gin.Context, info *relaycommon.RelayInfo) (map[string]any, error) {
	if a.happyWan == nil {
		return nil, fmt.Errorf("no task usage meter for model %s", info.UpstreamModelName)
	}
	return a.ExtractUsageFacts(c, info), nil
}

func (a *TaskAdaptor) ExtractUsageFacts(_ *gin.Context, _ *relaycommon.RelayInfo) map[string]any {
	r := a.happyWan
	if r == nil {
		return nil
	}
	seconds := *r.Parameters.Duration
	if seconds == -1 {
		seconds = happyWanMaxSeconds
	}
	for _, m := range r.Input.Media {
		if m.Type == "reference_video" {
			seconds += happyWanMaxSeconds
			break
		}
	}
	return map[string]any{"seconds": float64(seconds), "resolution": r.Parameters.Resolution}
}
