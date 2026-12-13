package billing

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"huabutv/backend/internal/kernel"
)

// VideoTokenEstimate 将像素帧公式估算与预留余量分离，便于上游未返回用量时按公式快照结算。
type VideoTokenEstimate struct {
	FormulaTokens              int64   `json:"formulaTokens"`
	ReservedTokens             int64   `json:"reservedTokens"`
	OutputWidth                int64   `json:"outputWidth"`
	OutputHeight               int64   `json:"outputHeight"`
	FramesPerSecond            int64   `json:"framesPerSecond"`
	OutputSeconds              int64   `json:"outputSeconds"`
	ReferenceSeconds           float64 `json:"referenceSeconds"`
	ReferenceDurationEstimated bool    `json:"referenceDurationEstimated"`
	DimensionsEstimated        bool    `json:"dimensionsEstimated"`
	ReservationMarginPercent   int64   `json:"reservationMarginPercent"`
}

type VideoDimensions struct {
	Width  int64
	Height int64
}

var arkVideoDimensions = map[string][]VideoDimensions{
	"480p":  {{864, 496}, {752, 560}, {640, 640}, {560, 752}, {496, 864}, {992, 432}},
	"720p":  {{1280, 720}, {1112, 834}, {960, 960}, {834, 1112}, {720, 1280}, {1470, 630}},
	"1080p": {{1920, 1080}, {1664, 1248}, {1440, 1440}, {1248, 1664}, {1080, 1920}, {2206, 946}},
	"2160p": {{3840, 2160}, {3326, 2494}, {2880, 2880}, {2494, 3326}, {2160, 3840}, {4398, 1886}},
}

var arkVideo10Dimensions = map[string][]VideoDimensions{
	"480p":  {{864, 480}, {736, 544}, {640, 640}, {544, 736}, {480, 864}, {960, 416}},
	"720p":  {{1248, 704}, {1120, 832}, {960, 960}, {832, 1120}, {704, 1248}, {1504, 640}},
	"1080p": {{1920, 1088}, {1664, 1248}, {1440, 1440}, {1248, 1664}, {1088, 1920}, {2176, 928}},
}

func stringVal(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// EstimateArkVideoTokenUsage 按官方像素帧公式 (输入秒数 + 输出秒数) * W * H * FPS / 1024 预估视频 Token 用量。
func EstimateArkVideoTokenUsage(input map[string]any) (*VideoTokenEstimate, error) {
	config, _ := input["config"].(map[string]any)
	seconds, err := strconv.ParseInt(strings.TrimSpace(fmt.Sprint(config["videoSeconds"])), 10, 64)
	if err != nil || seconds <= 0 || seconds > (math.MaxInt64-15_000)/1000 {
		return nil, kernel.BadAuthRequest("视频 Token 预估需要有效的正整数生成时长")
	}
	modelName := firstNonEmptyStr(stringVal(config["providerModelKey"]), stringVal(config["model"]))
	dimensions, dimensionsEstimated, err := ArkVideoBillingDimensions(stringVal(config["vquality"]), stringVal(config["size"]), modelName)
	if err != nil {
		return nil, err
	}
	referenceMillis, durationEstimated, err := VideoReferenceMillis(input["referenceVideos"])
	if err != nil {
		return nil, err
	}
	const fps, margin = int64(24), int64(10)
	if dimensions.Width > math.MaxInt64/dimensions.Height/fps {
		return nil, kernel.BadAuthRequest("视频尺寸超出 Token 计算范围")
	}
	pixels := dimensions.Width * dimensions.Height
	if seconds > (math.MaxInt64-referenceMillis)/1000 {
		return nil, kernel.BadAuthRequest("视频时长超出 Token 计算范围")
	}
	millis := seconds*1000 + referenceMillis
	if millis > (math.MaxInt64-1_023_999)/(pixels*fps) {
		return nil, kernel.BadAuthRequest("视频 Token 预估用量超出支持范围")
	}
	formulaTokens := (millis*pixels*fps + 1_023_999) / 1_024_000
	if formulaTokens > (math.MaxInt64-99)/(100+margin) {
		return nil, kernel.BadAuthRequest("视频 Token 预授权用量超出支持范围")
	}
	return &VideoTokenEstimate{
		FormulaTokens:              formulaTokens,
		ReservedTokens:             (formulaTokens*(100+margin) + 99) / 100,
		OutputWidth:                dimensions.Width,
		OutputHeight:               dimensions.Height,
		FramesPerSecond:            fps,
		OutputSeconds:              seconds,
		ReferenceSeconds:           float64(referenceMillis) / 1000,
		ReferenceDurationEstimated: durationEstimated,
		DimensionsEstimated:        dimensionsEstimated,
		ReservationMarginPercent:   margin,
	}, nil
}

func VideoReferenceMillis(raw any) (int64, bool, error) {
	if raw == nil {
		return 0, false, nil
	}
	references, ok := raw.([]any)
	if !ok || len(references) > 128 {
		return 0, false, kernel.BadAuthRequest("视频 Token 预估的参考视频参数无效")
	}
	var total int64
	unknown := false
	for _, rawReference := range references {
		media, ok := rawReference.(map[string]any)
		if rawReference != nil && !ok {
			return 0, false, kernel.BadAuthRequest("视频 Token 预估的参考视频参数无效")
		}
		value := media["durationMs"]
		if value == nil {
			unknown = true
			continue
		}
		duration, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
		if err != nil || duration < 0 || duration > math.MaxInt64-total {
			return 0, false, kernel.BadAuthRequest("参考视频时长参数无效，durationMs 必须为非负整数且不能溢出")
		}
		if duration == 0 {
			unknown = true
		}
		total += duration
	}
	if unknown {
		return max(total, 15_000), true, nil
	}
	return total, false, nil
}

func ArkVideoBillingDimensions(resolution, ratio, modelName string) (VideoDimensions, bool, error) {
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	ratio = strings.ToLower(strings.TrimSpace(ratio))
	if dimensions, ok := VideoPixelDimensions(ratio); ok {
		return dimensions, false, nil
	}
	defaulted := resolution == "" || resolution == "auto" || resolution == "high" || resolution == "medium"
	if defaulted {
		resolution = "720p"
	}
	if resolution == "low" {
		resolution = "480p"
	}
	if ratio == "" {
		ratio = "16:9"
		defaulted = true
	}
	switch resolution {
	case "480", "720", "1080", "2160":
		resolution += "p"
	case "4k":
		resolution = "2160p"
	case "2k":
		resolution = "1440p"
	}
	base, exists := arkVideoDimensions[resolution]
	if !exists {
		return VideoScaledDimensions(resolution, ratio)
	}
	ratios := []string{"16:9", "4:3", "1:1", "3:4", "9:16", "21:9"}
	ratio = strings.ToLower(strings.TrimSpace(ratio))
	adaptive := ratio == "adaptive" || ratio == "auto"
	ratioIndex := -1
	for index, value := range ratios {
		if value == ratio {
			ratioIndex = index
		}
	}
	if ratioIndex < 0 && !adaptive {
		return VideoScaledDimensions(resolution, ratio)
	}
	name := strings.ReplaceAll(strings.ToLower(modelName), ".", "-")
	is10 := strings.Contains(name, "seedance-1-0")
	is25 := strings.Contains(name, "seedance-2-5")
	known := is10 || is25 || strings.Contains(name, "seedance-1-5") || strings.Contains(name, "seedance-2-0")
	values := append([]VideoDimensions(nil), base...)
	if is10 {
		if resolution == "2160p" {
			defaulted = true
		} else {
			values = arkVideo10Dimensions[resolution]
		}
	} else if is25 && resolution == "480p" {
		values[0], values[4] = VideoDimensions{854, 480}, VideoDimensions{480, 854}
	} else if !known {
		for index, value := range arkVideo10Dimensions[resolution] {
			if value.Width*value.Height > values[index].Width*values[index].Height {
				values[index] = value
			}
		}
	}
	if !adaptive {
		return values[ratioIndex], !known || defaulted, nil
	}
	largest := values[0]
	for _, value := range values[1:] {
		if value.Width*value.Height > largest.Width*largest.Height {
			largest = value
		}
	}
	return largest, true, nil
}

func VideoPixelDimensions(size string) (VideoDimensions, bool) {
	parts := strings.Split(strings.ReplaceAll(size, "×", "x"), "x")
	if len(parts) != 2 {
		return VideoDimensions{}, false
	}
	w, ew := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	h, eh := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	return VideoDimensions{Width: w, Height: h}, ew == nil && eh == nil && w > 0 && h > 0
}

func VideoScaledDimensions(resolution, ratio string) (VideoDimensions, bool, error) {
	raw := strings.TrimSuffix(strings.TrimSuffix(resolution, "横"), "竖")
	edge, err := strconv.ParseInt(strings.TrimSuffix(raw, "p"), 10, 64)
	if err != nil || edge <= 0 {
		return VideoDimensions{}, false, kernel.BadAuthRequest("视频 Token 计费需要有效分辨率或明确的宽×高尺寸")
	}
	if ratio == "auto" || ratio == "adaptive" {
		ratio = "16:9"
	}
	parts := strings.Split(ratio, ":")
	if len(parts) != 2 {
		return VideoDimensions{}, false, kernel.BadAuthRequest("视频 Token 计费需要有效画幅比例")
	}
	w, ew := strconv.ParseInt(parts[0], 10, 64)
	h, eh := strconv.ParseInt(parts[1], 10, 64)
	if ew != nil || eh != nil || w <= 0 || h <= 0 || edge > (math.MaxInt64-min(w, h))/max(w, h) {
		return VideoDimensions{}, false, kernel.BadAuthRequest("视频画幅超出 Token 计算范围")
	}
	longEdge := (edge*max(w, h) + min(w, h) - 1) / min(w, h)
	longEdge = (longEdge + 1) / 2 * 2
	if w >= h {
		return VideoDimensions{Width: longEdge, Height: edge}, true, nil
	}
	return VideoDimensions{Width: edge, Height: longEdge}, true, nil
}
