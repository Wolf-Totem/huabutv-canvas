package app

import (
	"fmt"
	"math"
	"strings"

	"huabutv/backend/internal/previspath"
)

// 路径动画纯几何与关键帧展开算法已下沉至 internal/previspath；
// 本文件负责场景 JSON 解析、Agent patch 应用与 HTTP 400 校验错误包装。

const (
	cloudAgentPrevisPathMaxPoints   = previspath.MaxPoints
	cloudAgentPrevisPathMaxSamples  = previspath.MaxSamples
	cloudAgentPrevisPathSampleRate  = previspath.SampleRate
	cloudAgentPrevisMaxSketchPaths  = previspath.MaxSketchPaths
	cloudAgentPrevisSketchLabelMax  = previspath.SketchLabelMax
	cloudAgentPrevisPathMaxDuration = previspath.MaxDuration
)

var cloudAgentPrevisPathEasings = previspath.Easings

type cloudAgentPrevisPathSpec = previspath.Spec
type cloudAgentPrevisPathPlan = previspath.Plan

func cloudAgentPrevisPlanPath(spec cloudAgentPrevisPathSpec, shotDuration float64) (cloudAgentPrevisPathPlan, error) {
	plan, err := previspath.PlanPath(spec, shotDuration)
	if err != nil {
		return cloudAgentPrevisPathPlan{}, BadAuthRequest(err.Error())
	}
	return plan, nil
}

func cloudAgentPrevisBuildPathKeyframes(id string, rotation, scale []float64, spec cloudAgentPrevisPathSpec, shotDuration float64, locked bool) ([]map[string]any, error) {
	frames, err := previspath.BuildKeyframes(id, rotation, scale, spec, shotDuration, locked)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	return frames, nil
}

// cloudAgentPrevisSketchPath 按 id 或标签（不区分大小写）找用户画的参考轨迹。
func cloudAgentPrevisSketchPath(scene map[string]any, ref string) ([][]float64, error) {
	wanted := strings.TrimSpace(ref)
	labels := make([]string, 0)
	for _, path := range creationMaps(scene["paths"]) {
		label := stringValue(path["label"])
		labels = append(labels, label)
		if stringValue(path["id"]) != wanted && !strings.EqualFold(label, wanted) {
			continue
		}
		points := make([][]float64, 0)
		for _, raw := range creationAnyList(path["points"]) {
			if point, ok := cloudAgentPrevisNumberVec3(raw); ok {
				points = append(points, point)
			}
		}
		return points, nil
	}
	if len(labels) == 0 {
		return nil, BadAuthRequest("场景里还没有参考轨迹；请用户在世界引擎里不选对象、用画笔或折线画一条，或改用 pathPoints 给出坐标")
	}
	return nil, BadAuthRequest(fmt.Sprintf("参考轨迹 %q 不存在，现有：%s", wanted, strings.Join(labels, "、")))
}

func creationAnyList(value any) []any {
	switch items := value.(type) {
	case []any:
		return items
	case [][]float64:
		result := make([]any, 0, len(items))
		for _, item := range items {
			result = append(result, item)
		}
		return result
	}
	return nil
}

// cloudAgentPrevisPathSource 解析 pathId：先找参考轨迹（scene.paths 的标签或 ID），再找已有路径的对象或摄影机（ID 或名称）。
// 复用对象或摄影机的路径时连同速率、运动规律、曲线、段速与停留一起带过来，节奏与原路径一致。
func cloudAgentPrevisPathSource(scene map[string]any, ref string) (cloudAgentPrevisPathSpec, bool, error) {
	wanted := strings.TrimSpace(ref)
	for _, path := range creationMaps(scene["paths"]) {
		if stringValue(path["id"]) == wanted || strings.EqualFold(stringValue(path["label"]), wanted) {
			points, err := cloudAgentPrevisSketchPath(scene, wanted)
			// 参考轨迹按画下的折线走：画笔笔画本身已足够密，再套曲线会让高度超出用户画的值。
			return cloudAgentPrevisPathSpec{Points: points}, false, err
		}
	}
	for _, collection := range []string{"cameras", "objects"} {
		for _, item := range creationMaps(scene[collection]) {
			if stringValue(item["id"]) != wanted && stringValue(item["name"]) != wanted {
				continue
			}
			motionPath, ok := item["motionPath"].(map[string]any)
			if !ok {
				return cloudAgentPrevisPathSpec{}, true, BadAuthRequest(fmt.Sprintf("《%s》没有路径动画，不能作为 pathId", truncateRunes(stringValue(item["name"]), 40)))
			}
			spec := cloudAgentPrevisPathSpec{
				Speed: stringValue(motionPath["speed"]), MetersPerSecond: numberValue(motionPath["metersPerSecond"], 0), Duration: numberValue(motionPath["duration"], 0),
				StartDelay: numberValue(motionPath["startDelay"], 0), Easing: stringValue(motionPath["easing"]), Curve: boolValue(motionPath["curve"], false),
			}
			for _, raw := range creationAnyList(motionPath["points"]) {
				if point, ok := cloudAgentPrevisNumberVec3(raw); ok {
					spec.Points = append(spec.Points, point)
				}
			}
			for _, raw := range creationAnyList(motionPath["speeds"]) {
				spec.Speeds = append(spec.Speeds, numberValue(raw, 1))
			}
			for _, raw := range creationAnyList(motionPath["holds"]) {
				spec.Holds = append(spec.Holds, numberValue(raw, 0))
			}
			return spec, true, nil
		}
	}
	_, err := cloudAgentPrevisSketchPath(scene, wanted)
	if err == nil {
		err = BadAuthRequest(fmt.Sprintf("pathId %q 既不是参考轨迹，也不是带路径的对象或摄影机", wanted))
	}
	return cloudAgentPrevisPathSpec{}, false, err
}

// cloudAgentPrevisSetMotionPath 处理 object_motion_path_set：目标可以是对象或摄影机；
// 点来自 pathPoints（Y=离地高度）或 pathId（参考轨迹、或另一个对象 / 摄影机的路径）；easing 是运动规律，duration 是移动用时。
func cloudAgentPrevisSetMotionPath(scene map[string]any, item map[string]any, operation cloudAgentPrevisPatchOperation, duration float64, locked bool) (string, error) {
	spec := cloudAgentPrevisPathSpec{Points: operation.PathPoints}
	copied := false
	if operation.PathID != nil && strings.TrimSpace(*operation.PathID) != "" {
		if len(operation.PathPoints) > 0 {
			return "", BadAuthRequest("pathPoints 与 pathId 只能给一个")
		}
		source, fromOwner, err := cloudAgentPrevisPathSource(scene, *operation.PathID)
		if err != nil {
			return "", err
		}
		spec, copied = source, fromOwner
	}
	if operation.Height != nil {
		if err := cloudAgentPrevisFiniteInRange(*operation.Height, "height", 0, 50); err != nil {
			return "", err
		}
	}
	points := make([][]float64, 0, len(spec.Points))
	for _, point := range spec.Points {
		if len(point) != 3 {
			return "", BadAuthRequest("路径点必须包含 3 个数字")
		}
		next := []float64{point[0], point[1], point[2]}
		switch {
		case operation.Height != nil:
			next[1] = *operation.Height
		case copied && locked:
			next[1] = 0
		}
		points = append(points, next)
	}
	spec.Points = points
	if operation.PathSpeed != "" || spec.Speed == "" {
		spec.Speed = operation.PathSpeed
		if spec.Speed == "" {
			spec.Speed = "walk"
		}
		if operation.PathSpeed != "" {
			spec.MetersPerSecond = 0
		}
	}
	if err := cloudAgentPrevisValidateEnum(spec.Speed, "pathSpeed", "slow", "walk", "run"); err != nil {
		return "", err
	}
	if operation.Easing != "" {
		spec.Easing = operation.Easing
	}
	if spec.Easing == "" {
		spec.Easing = "linear"
	}
	if err := cloudAgentPrevisValidateEnum(spec.Easing, "路径运动规律 easing", cloudAgentPrevisPathEasings...); err != nil {
		return "", BadAuthRequest("路径 easing 只能是 linear（匀速）/ease_in（加速）/ease_out（减速）/smooth（缓入缓出）")
	}
	if operation.StartDelay != nil {
		spec.StartDelay = *operation.StartDelay
	} else if !copied {
		spec.StartDelay = 0
	}
	if err := cloudAgentPrevisFiniteInRange(spec.StartDelay, "startDelay", 0, duration); err != nil {
		return "", err
	}
	if operation.Duration != nil {
		if err := cloudAgentPrevisFiniteInRange(*operation.Duration, "duration", 0.1, cloudAgentPrevisPathMaxDuration); err != nil {
			return "", err
		}
		spec.Duration = *operation.Duration
	}
	spec.Orient = locked
	if operation.OrientToPath != nil {
		spec.Orient = *operation.OrientToPath
	}
	if locked {
		for index, point := range points {
			if point[1] < 0 {
				return "", BadAuthRequest(fmt.Sprintf("pathPoints[%d] 的高度不能低于地面 0 米", index))
			}
		}
	}
	transform := cloudAgentPrevisMapTransform(item)
	rotation, ok := cloudAgentPrevisNumberVec3(transform["rotation"])
	if !ok {
		rotation = []float64{0, 0, 0}
	}
	scale, ok := cloudAgentPrevisNumberVec3(transform["scale"])
	if !ok {
		scale = []float64{1, 1, 1}
	}
	keyframes, err := cloudAgentPrevisBuildPathKeyframes(stringValue(item["id"]), rotation, scale, spec, duration, locked)
	if err != nil {
		return "", err
	}
	stored := make([]any, 0, len(points))
	top := 0.0
	for _, point := range points {
		stored = append(stored, cloudAgentPrevisVec3(point))
		top = math.Max(top, point[1])
	}
	motionPath := map[string]any{"points": stored, "speed": spec.Speed, "startDelay": spec.StartDelay, "orientToPath": spec.Orient}
	if spec.Easing != "linear" {
		motionPath["easing"] = spec.Easing
	}
	if spec.Duration > 0 {
		motionPath["duration"] = spec.Duration
	}
	if spec.MetersPerSecond > 0 {
		motionPath["metersPerSecond"] = spec.MetersPerSecond
	}
	if spec.Curve && len(points) > 2 {
		motionPath["curve"] = true
	}
	if len(spec.Speeds) == len(points)-1 {
		motionPath["speeds"] = previspath.FloatList(spec.Speeds)
	}
	if len(spec.Holds) == len(points) {
		motionPath["holds"] = previspath.FloatList(spec.Holds)
	}
	item["motionPath"] = motionPath
	// 与 UI 画走位一致：整条路径接管 transform 轨道，避免走完后跳回旧手工帧。
	item["keyframes"] = keyframes
	plan, _ := cloudAgentPrevisPlanPath(spec, duration)
	summary := fmt.Sprintf("《%s》沿 %d 个途经点的路径移动 %.1f–%.1fs，约 %.1f 米，%s", truncateRunes(stringValue(item["name"]), 40), len(points), plan.Start, plan.End, plan.Length, spec.Easing)
	if top > 0.05 {
		summary += fmt.Sprintf("，最高离地 %.1f 米", top)
	}
	if copied {
		summary += "，路线复用自 " + truncateRunes(strings.TrimSpace(*operation.PathID), 40)
	}
	if plan.Compressed {
		summary += "；镜头时长不够，已整体加速压缩"
	}
	return summary, nil
}

func cloudAgentPrevisValidateNumberList(value any, label string, length int, low, high float64) error {
	if value == nil {
		return nil
	}
	items, ok := value.([]any)
	if !ok || len(items) != length {
		return BadAuthRequest(fmt.Sprintf("%s 必须是 %d 个数字", label, length))
	}
	for _, item := range items {
		if err := cloudAgentPrevisFiniteInRange(numberValue(item, math.NaN()), label, low, high); err != nil {
			return err
		}
	}
	return nil
}

// cloudAgentPrevisValidateMotionPath 校验对象与摄影机的路径（含浏览器写入的速率、运动规律、停留）。
func cloudAgentPrevisValidateMotionPath(motionPath map[string]any) error {
	points, pointsOK := motionPath["points"].([]any)
	if !pointsOK || len(points) < 2 || len(points) > cloudAgentPrevisPathMaxPoints {
		return BadAuthRequest("世界引擎 motionPath 点数无效")
	}
	for index, point := range points {
		value, ok := cloudAgentPrevisNumberVec3(point)
		if !ok {
			return BadAuthRequest(fmt.Sprintf("世界引擎 motionPath 点 %d 无效", index))
		}
		if err := cloudAgentPrevisValidateVec3(value, "motionPath point"); err != nil {
			return err
		}
	}
	if err := cloudAgentPrevisValidateEnum(stringValue(motionPath["speed"]), "motionPath speed", "slow", "walk", "run"); err != nil {
		return err
	}
	if err := cloudAgentPrevisFiniteInRange(numberValue(motionPath["startDelay"], math.NaN()), "motionPath startDelay", 0, 60); err != nil {
		return err
	}
	if easing := stringValue(motionPath["easing"]); easing != "" {
		if err := cloudAgentPrevisValidateEnum(easing, "motionPath easing", cloudAgentPrevisPathEasings...); err != nil {
			return err
		}
	}
	if value, ok := motionPath["duration"]; ok && value != nil {
		if err := cloudAgentPrevisFiniteInRange(numberValue(value, math.NaN()), "motionPath duration", 0.1, cloudAgentPrevisPathMaxDuration); err != nil {
			return err
		}
	}
	if value, ok := motionPath["metersPerSecond"]; ok && value != nil {
		if err := cloudAgentPrevisFiniteInRange(numberValue(value, math.NaN()), "motionPath metersPerSecond", 0.05, 100); err != nil {
			return err
		}
	}
	if value, ok := motionPath["curve"]; ok && value != nil {
		if _, isBool := value.(bool); !isBool {
			return BadAuthRequest("motionPath curve 必须是布尔值")
		}
	}
	if err := cloudAgentPrevisValidateNumberList(motionPath["speeds"], "motionPath speeds", len(points)-1, 0.1, 10); err != nil {
		return err
	}
	return cloudAgentPrevisValidateNumberList(motionPath["holds"], "motionPath holds", len(points), 0, 60)
}

// cloudAgentPrevisValidateSketchPaths 校验用户画的参考轨迹。
func cloudAgentPrevisValidateSketchPaths(scene map[string]any) error {
	raw, ok := scene["paths"]
	if !ok || raw == nil {
		return nil
	}
	paths := creationMaps(raw)
	if len(paths) > cloudAgentPrevisMaxSketchPaths {
		return BadAuthRequest(fmt.Sprintf("参考轨迹最多 %d 条", cloudAgentPrevisMaxSketchPaths))
	}
	seen := map[string]bool{}
	for _, path := range paths {
		id := stringValue(path["id"])
		if err := validateCloudAgentID(id, "参考轨迹 ID", 80); err != nil {
			return err
		}
		if seen[id] {
			return BadAuthRequest("参考轨迹 ID 重复")
		}
		seen[id] = true
		if err := cloudAgentPrevisValidateText(stringValue(path["label"]), "参考轨迹标签", cloudAgentPrevisSketchLabelMax, true); err != nil {
			return err
		}
		points := creationAnyList(path["points"])
		if len(points) < 2 || len(points) > cloudAgentPrevisPathMaxPoints {
			return BadAuthRequest("参考轨迹点数无效")
		}
		for _, point := range points {
			value, ok := cloudAgentPrevisNumberVec3(point)
			if !ok {
				return BadAuthRequest("参考轨迹点坐标无效")
			}
			if err := cloudAgentPrevisValidateVec3(value, "参考轨迹点"); err != nil {
				return err
			}
		}
	}
	return nil
}

func cloudAgentPrevisProjectPoints(points []any) ([]any, float64, float64) {
	vecs := make([][]float64, 0, len(points))
	for _, raw := range points {
		if point, ok := cloudAgentPrevisNumberVec3(raw); ok {
			vecs = append(vecs, point)
		}
	}
	return previspath.ProjectPoints(vecs)
}

// cloudAgentPrevisProjectSketchPaths 读场景时返回参考轨迹：标签、点（Y=离地高度）、长度与最高点，Agent 按标签用 pathId 引用。
func cloudAgentPrevisProjectSketchPaths(scene map[string]any) []map[string]any {
	result := make([]map[string]any, 0)
	for _, path := range creationMaps(scene["paths"]) {
		points, length, top := cloudAgentPrevisProjectPoints(creationAnyList(path["points"]))
		result = append(result, map[string]any{"id": stringValue(path["id"]), "label": stringValue(path["label"]), "points": points, "length": length, "maxHeight": top})
	}
	return result
}

// cloudAgentPrevisProjectMotionPath 投影对象或摄影机已有的路径动画，Agent 才能在原路径上微调。
func cloudAgentPrevisProjectMotionPath(item map[string]any) map[string]any {
	motionPath, ok := item["motionPath"].(map[string]any)
	if !ok {
		return nil
	}
	points, length, top := cloudAgentPrevisProjectPoints(creationAnyList(motionPath["points"]))
	result := map[string]any{"points": points, "length": length, "maxHeight": top, "startDelay": numberValue(motionPath["startDelay"], 0), "speed": stringValue(motionPath["speed"])}
	if easing := stringValue(motionPath["easing"]); easing != "" {
		result["easing"] = easing
	}
	if value, ok := motionPath["duration"]; ok {
		result["duration"] = numberValue(value, 0)
	}
	if boolValue(motionPath["curve"], false) {
		result["curve"] = true
	}
	frames := creationMaps(item["keyframes"])
	if len(frames) > 0 {
		result["end"] = numberValue(frames[len(frames)-1]["time"], 0)
	}
	return result
}

// cloudAgentPrevisPathRules 写进 catalog.rules：路径、高度、速率与运动规律。
const cloudAgentPrevisPathRules = "沿路线移动用 object_motion_path_set：id 可以是演员、道具或摄影机；pathPoints 的 Y 是离地高度（米，地面为 0），演员给高度即悬空飞行；pathId 代替 pathPoints，可传参考轨迹标签（scene.paths，如 路径1）或另一个对象 / 摄影机的 ID（复用它的路径与节奏；交给演员时默认贴地），height 把整条路径放到同一离地高度；duration=移动用时（秒，省略按 pathSpeed 步速），startDelay=开始秒，easing=运动规律 linear 匀速/ease_in 加速/ease_out 减速/smooth 缓入缓出。读场景时 objects[].motionPath / cameras[].motionPath 是已有路径，微调时改点后整条重写。"
