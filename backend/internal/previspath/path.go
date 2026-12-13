// Package previspath 封装世界引擎（3D 预演）路径动画的纯几何与关键帧展开算法：
// 途经点（Y 为离地高度，地面 0 米）+ 速率 + 分段速度倍率 + 停留 + 运动规律 + Catmull-Rom 曲线。
// 规则与 web/src/lib/canvas/previs/previs-motion-path.ts 完全一致，通过同一组黄金数值互相校对。
package previspath

import (
	"errors"
	"fmt"
	"math"
)

const (
	MaxPoints      = 64
	MaxSamples     = 200
	SampleRate     = 10
	MaxSketchPaths = 32
	SketchLabelMax = 16
	MaxDuration    = 60
)

var (
	Easings = []string{"linear", "ease_in", "ease_out", "smooth"}
	Speeds  = map[string]float64{"slow": 0.7, "walk": 1.4, "run": 3.5}
)

// Spec 描述一条路径动画的几何与节奏规格。
type Spec struct {
	Points          [][]float64
	Speed           string
	MetersPerSecond float64
	Duration        float64
	StartDelay      float64
	Orient          bool
	Easing          string
	Curve           bool
	Speeds          []float64
	Holds           []float64
}

// Geometry 是展开（折线或 Catmull-Rom 细分）后的顶点序列及索引映射。
type Geometry struct {
	Vertices       [][]float64
	WaypointVertex []int
	EdgeSegment    []int
}

// Plan 是路径时间规划的结果（含镜头时长不足时的自动压缩标记）。
type Plan struct {
	Geometry   Geometry
	EdgeTimes  []float64
	Holds      []float64
	Start      float64
	Length     float64
	Travel     float64
	End        float64
	Compressed bool
	Stationary bool
}

// Clamp 将数值限制在 [low, high] 闭区间内。
func Clamp(value, low, high float64) float64 {
	return math.Min(high, math.Max(low, value))
}

// Round 按倍率 digits（如 100 / 1000 / 10000）四舍五入。
func Round(value, digits float64) float64 {
	return math.Round(value*digits) / digits
}

// Ease 计算归一化进度 [0, 1] 对应的运动规律缓动值。
func Ease(easing string, value float64) float64 {
	w := Clamp(value, 0, 1)
	switch easing {
	case "ease_in":
		return w * w
	case "ease_out":
		return 1 - (1-w)*(1-w)
	case "smooth":
		return w * w * (3 - 2*w)
	}
	return w
}

// ValidateVec3 校验三维坐标数组长度及有效范围。
func ValidateVec3(value []float64, label string) error {
	if len(value) != 3 {
		return errors.New(label + "必须是包含3个数字的数组")
	}
	for _, number := range value {
		if math.IsNaN(number) || math.IsInf(number, 0) || math.Abs(number) > 100000 {
			return errors.New(label + "包含无效或超出范围的数字")
		}
	}
	return nil
}

// Vec3Any 将 3 元浮点切片包装成 JSON 友好的 []any。
func Vec3Any(value []float64) []any {
	return []any{value[0], value[1], value[2]}
}

// FloatList 将浮点切片包装成 []any。
func FloatList(values []float64) []any {
	result := make([]any, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}

// EffectiveSpeed 返回路径实际生效的移动速度（米/秒）。
func (spec Spec) EffectiveSpeed() float64 {
	if spec.MetersPerSecond > 0 && !math.IsInf(spec.MetersPerSecond, 0) {
		return Clamp(spec.MetersPerSecond, 0.05, 100)
	}
	if value, ok := Speeds[spec.Speed]; ok {
		return value
	}
	return Speeds["walk"]
}

// GeometryOf：折线直接用途经点；平滑曲线用均匀 Catmull-Rom，每段细分 clamp(floor(200/段数), 1, 8)。
func GeometryOf(points [][]float64, curve bool) Geometry {
	count := len(points)
	copyPoint := func(point []float64) []float64 { return []float64{point[0], point[1], point[2]} }
	if !curve || count < 3 {
		geometry := Geometry{}
		for index, point := range points {
			geometry.Vertices = append(geometry.Vertices, copyPoint(point))
			geometry.WaypointVertex = append(geometry.WaypointVertex, index)
			if index > 0 {
				geometry.EdgeSegment = append(geometry.EdgeSegment, index-1)
			}
		}
		return geometry
	}
	subdivisions := int(Clamp(math.Floor(float64(MaxSamples)/float64(count-1)), 1, 8))
	geometry := Geometry{}
	for segment := 0; segment < count-1; segment++ {
		p0, p1, p2, p3 := points[max(0, segment-1)], points[segment], points[segment+1], points[min(count-1, segment+2)]
		geometry.WaypointVertex = append(geometry.WaypointVertex, len(geometry.Vertices))
		for step := 0; step < subdivisions; step++ {
			t := float64(step) / float64(subdivisions)
			t2, t3 := t*t, t*t*t
			if step == 0 {
				geometry.Vertices = append(geometry.Vertices, copyPoint(p1))
			} else {
				axis := func(i int) float64 {
					return 0.5 * (2*p1[i] + (-p0[i]+p2[i])*t + (2*p0[i]-5*p1[i]+4*p2[i]-p3[i])*t2 + (-p0[i]+3*p1[i]-3*p2[i]+p3[i])*t3)
				}
				geometry.Vertices = append(geometry.Vertices, []float64{axis(0), axis(1), axis(2)})
			}
			geometry.EdgeSegment = append(geometry.EdgeSegment, segment)
		}
	}
	geometry.WaypointVertex = append(geometry.WaypointVertex, len(geometry.Vertices))
	geometry.Vertices = append(geometry.Vertices, copyPoint(points[count-1]))
	return geometry
}

// PlanPath 计算整条路径的总长、各边耗时、停留及必要时的整体加速压缩。
func PlanPath(spec Spec, shotDuration float64) (Plan, error) {
	points := spec.Points
	if len(points) < 2 || len(points) > MaxPoints {
		return Plan{}, fmt.Errorf("路径需要 2 到 %d 个途经点", MaxPoints)
	}
	for index, point := range points {
		if err := ValidateVec3(point, fmt.Sprintf("pathPoints[%d]", index)); err != nil {
			return Plan{}, err
		}
	}
	geometry := GeometryOf(points, spec.Curve)
	speed := spec.EffectiveSpeed()
	segmentSpeed := func(segment int) float64 {
		if segment < len(spec.Speeds) && !math.IsNaN(spec.Speeds[segment]) && !math.IsInf(spec.Speeds[segment], 0) {
			return Clamp(spec.Speeds[segment], 0.1, 10)
		}
		return 1
	}
	edgeTimes := make([]float64, len(geometry.EdgeSegment))
	length, travel := 0.0, 0.0
	for index := range geometry.EdgeSegment {
		a, b := geometry.Vertices[index], geometry.Vertices[index+1]
		edge := math.Sqrt((b[0]-a[0])*(b[0]-a[0]) + (b[1]-a[1])*(b[1]-a[1]) + (b[2]-a[2])*(b[2]-a[2]))
		length += edge
		edgeTimes[index] = edge / (speed * segmentSpeed(geometry.EdgeSegment[index]))
		travel += edgeTimes[index]
	}
	if length < 0.01 {
		return Plan{}, errors.New("路径起终点过近，无法形成移动")
	}
	if spec.Duration > 0 {
		factor := Clamp(spec.Duration, 0.1, MaxDuration) / travel
		for index := range edgeTimes {
			edgeTimes[index] *= factor
		}
		travel *= factor
	}
	holds := make([]float64, len(points))
	holdTotal := 0.0
	for index := range points {
		if index < len(points)-1 && index < len(spec.Holds) && !math.IsNaN(spec.Holds[index]) {
			holds[index] = Clamp(spec.Holds[index], 0, 60)
			holdTotal += holds[index]
		}
	}
	total := shotDuration
	if !(total > 0) {
		total = 5
	}
	start := Clamp(spec.StartDelay, 0, total)
	available := total - start
	plan := Plan{Geometry: geometry, EdgeTimes: edgeTimes, Holds: holds, Start: start, Length: length, Travel: travel, End: start}
	if available <= 0.05 {
		plan.Stationary = true
		return plan, nil
	}
	if travel+holdTotal > available {
		factor := available / (travel + holdTotal)
		for index := range edgeTimes {
			edgeTimes[index] *= factor
		}
		for index := range holds {
			holds[index] *= factor
		}
		travel *= factor
		holdTotal *= factor
		plan.Compressed = true
	}
	plan.Travel = travel
	plan.End = start + travel + holdTotal
	return plan, nil
}

// BuildKeyframes 展开路径；关键帧 id 为 `<id>-path-<n>`，startDelay 前的等待帧为 `<id>-path-hold`。
// 演员（locked=true）位置 Y 锁 0，路径高度写进关键帧 lift；摄影机与道具直接写位置高度。
func BuildKeyframes(id string, rotation, scale []float64, spec Spec, shotDuration float64, locked bool) ([]map[string]any, error) {
	plan, err := PlanPath(spec, shotDuration)
	if err != nil {
		return nil, err
	}
	vertices, waypointVertex := plan.Geometry.Vertices, plan.Geometry.WaypointVertex
	lastYaw := rotation[1]
	heading := func(from, to []float64) float64 {
		if !spec.Orient {
			return rotation[1]
		}
		dx, dz := to[0]-from[0], to[2]-from[2]
		if math.Hypot(dx, dz) > 1e-5 {
			lastYaw = math.Atan2(dx, dz)
		}
		return lastYaw
	}
	vertexYaw := func(index int) float64 {
		return heading(vertices[max(0, index-1)], vertices[min(len(vertices)-1, index+1)])
	}
	round3 := func(value float64) float64 { return Round(value, 1000) }
	round4 := func(value float64) float64 { return Round(value, 10000) }
	frames := make([]map[string]any, 0)
	counter := 0
	lastTime := math.Inf(-1)
	push := func(time float64, point []float64, yaw float64, suffix string) {
		rounded := round3(time)
		if len(frames) > 0 && rounded <= lastTime+1e-4 {
			return
		}
		if suffix == "" {
			counter++
			suffix = fmt.Sprintf("%d", counter)
		}
		height := round4(point[1])
		if locked {
			height = round4(math.Max(0, point[1]))
		}
		y := height
		if locked {
			y = 0
		}
		frame := map[string]any{
			"id": fmt.Sprintf("%s-path-%s", id, suffix), "time": rounded, "easing": "linear",
			"transform": map[string]any{"position": []any{round4(point[0]), y, round4(point[2])}, "rotation": []any{rotation[0], yaw, rotation[2]}, "scale": Vec3Any(scale)},
		}
		if locked && height > 1e-4 {
			frame["lift"] = height
		}
		frames = append(frames, frame)
		lastTime = rounded
	}
	if plan.Stationary {
		push(plan.Start, vertices[0], vertexYaw(0), "hold")
		return frames, nil
	}
	if plan.Start > 0 {
		push(0, vertices[0], vertexYaw(0), "hold")
	}
	current := plan.Start
	push(current, vertices[0], vertexYaw(0), "")
	if plan.Holds[0] > 0 {
		current += plan.Holds[0]
		push(current, vertices[0], vertexYaw(0), "")
	}
	type leg struct{ from, to, waypoint int }
	legs := make([]leg, 0)
	legStart := 0
	for waypoint := 1; waypoint < len(waypointVertex); waypoint++ {
		if waypoint == len(waypointVertex)-1 || plan.Holds[waypoint] > 0 {
			legs = append(legs, leg{waypointVertex[legStart], waypointVertex[waypoint], waypoint})
			legStart = waypoint
		}
	}
	easing := spec.Easing
	if easing == "" {
		easing = "linear"
	}
	rate := float64(SampleRate)
	if plan.Travel*rate > MaxSamples {
		rate = MaxSamples / plan.Travel
	}
	for _, item := range legs {
		cumulative := []float64{0}
		for edge := item.from; edge < item.to; edge++ {
			cumulative = append(cumulative, cumulative[len(cumulative)-1]+plan.EdgeTimes[edge])
		}
		legTime := cumulative[len(cumulative)-1]
		if easing == "linear" {
			for vertex := item.from + 1; vertex <= item.to; vertex++ {
				push(current+cumulative[vertex-item.from], vertices[vertex], vertexYaw(vertex), "")
			}
		} else {
			samples := max(2, int(math.Ceil(legTime*rate)))
			edge := 0
			for step := 1; step <= samples; step++ {
				w := float64(step) / float64(samples)
				target := Ease(easing, w) * legTime
				for edge < item.to-item.from-1 && cumulative[edge+1] < target {
					edge++
				}
				span := cumulative[edge+1] - cumulative[edge]
				k := 1.0
				if span > 1e-9 {
					k = Clamp((target-cumulative[edge])/span, 0, 1)
				}
				a, b := vertices[item.from+edge], vertices[item.from+edge+1]
				point := []float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
				var yaw float64
				if step == samples {
					yaw = vertexYaw(item.from + edge + 1)
				} else {
					yaw = heading(a, b)
				}
				push(current+w*legTime, point, yaw, "")
			}
		}
		current += legTime
		if hold := plan.Holds[item.waypoint]; hold > 0 {
			current += hold
			push(current, vertices[item.to], vertexYaw(item.to), "")
		}
	}
	return frames, nil
}

// ProjectPoints 投影路径点列表，返回四舍五入后的点、总长度与最高离地高度。
func ProjectPoints(points [][]float64) ([]any, float64, float64) {
	result := make([]any, 0, len(points))
	length, top := 0.0, 0.0
	var previous []float64
	for _, point := range points {
		if len(point) != 3 {
			continue
		}
		result = append(result, []any{Round(point[0], 100), Round(point[1], 100), Round(point[2], 100)})
		if previous != nil {
			length += math.Sqrt((point[0]-previous[0])*(point[0]-previous[0]) + (point[1]-previous[1])*(point[1]-previous[1]) + (point[2]-previous[2])*(point[2]-previous[2]))
		}
		top = math.Max(top, point[1])
		previous = point
	}
	return result, Round(length, 100), Round(top, 100)
}
