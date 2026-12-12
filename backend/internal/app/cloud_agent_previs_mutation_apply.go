package app

import (
	"fmt"
	"math"

	"huabutv/backend/internal/repository"
)

// 3D 预演场景变更执行：对象/镜头补丁应用、动作绑定与画布落库。

func cloudAgentPrevisApplyObjectPatch(objects *[]map[string]any, operation cloudAgentPrevisPatchOperation, index int) (cloudAgentApprovalPreviewItem, error) {
	items := *objects
	byID, err := cloudAgentPrevisIDSet(items, "导演对象 ID")
	if err != nil {
		return cloudAgentApprovalPreviewItem{}, err
	}
	if err := validateCloudAgentID(operation.ID, fmt.Sprintf("operations[%d].id", index), 80); err != nil {
		return cloudAgentApprovalPreviewItem{}, err
	}
	existing := byID[operation.ID]
	summary := ""
	addedTitle := ""
	switch operation.Type {
	case "object_add":
		if existing != nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增对象 ID 已存在")
		}
		if operation.Kind == "prop" || operation.Kind == "layout" {
			position, rotation, scale := []float64{0, 0, 0}, []float64{0, 0, 0}, []float64{1, 1, 1}
			if operation.Position != nil {
				position = *operation.Position
			}
			if operation.Rotation != nil {
				rotation = *operation.Rotation
			}
			if operation.Scale != nil {
				scale = *operation.Scale
			}
			for label, value := range map[string][]float64{"position": position, "rotation": rotation, "scale": scale} {
				if err := cloudAgentPrevisValidateVec3(value, label); err != nil {
					return cloudAgentApprovalPreviewItem{}, err
				}
			}
			if operation.Color != nil {
				if err := cloudAgentPrevisValidateColor(*operation.Color, "对象颜色"); err != nil {
					return cloudAgentApprovalPreviewItem{}, err
				}
			}
			name := ""
			if operation.Name != nil {
				name = *operation.Name
			}
			item, title, err := cloudAgentPrevisAddCatalogObject(operation, name, position, rotation, scale)
			if err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			items = append(items, item)
			addedTitle = title
			if operation.Kind == "layout" {
				summary = fmt.Sprintf("搭建布景《%s》", title)
			} else {
				summary = fmt.Sprintf("新增道具《%s》", title)
			}
			break
		}
		if operation.Kind != "primitive" && operation.Kind != "actor" {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增对象 kind 只支持 prop、layout、actor 或 primitive")
		}
		primitive := operation.Primitive
		if primitive == "" {
			// 演员缺省必须是人形；旧逻辑默认 box 会让 Agent 新增的演员渲染成方块。
			primitive = "box"
			if operation.Kind == "actor" {
				primitive = "character"
			}
		}
		if primitive != "box" && primitive != "sphere" && primitive != "cylinder" && primitive != "plane" && primitive != "character" {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增对象 primitive 不受支持")
		}
		name := "新对象"
		if operation.Name != nil {
			name = *operation.Name
		}
		if err := cloudAgentPrevisValidateText(name, "对象名称", cloudAgentPrevisTextLimit, true); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		position, rotation, scale := []float64{0, 0.5, 0}, []float64{0, 0, 0}, []float64{1, 1, 1}
		if operation.Kind == "actor" || primitive == "character" {
			// 演员原点在脚底：省略 position 时站在地面上，而不是悬在几何体默认的 0.5m。
			position = []float64{0, 0, 0}
		}
		if operation.Position != nil {
			position = *operation.Position
		}
		if operation.Rotation != nil {
			rotation = *operation.Rotation
		}
		if operation.Scale != nil {
			scale = *operation.Scale
		}
		if err := cloudAgentPrevisValidateVec3(position, "position"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if err := cloudAgentPrevisValidateVec3(rotation, "rotation"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if err := cloudAgentPrevisValidateVec3(scale, "scale"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.Color != nil {
			if err := cloudAgentPrevisValidateColor(*operation.Color, "对象颜色"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
		}
		if operation.Pose != "" {
			if err := cloudAgentPrevisValidatePose(operation.Pose); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
		}
		if operation.ParentID != nil && *operation.ParentID != "" {
			if err := validateCloudAgentID(*operation.ParentID, "对象 parentId", 80); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
		}
		defaultColor := "#8795a5"
		if operation.Kind == "actor" {
			// Assign a distinct colour based on current actor count so each new actor stands out
			actorCount := 0
			for _, obj := range items {
				if stringValue(obj["kind"]) == "actor" {
					actorCount++
				}
			}
			actorColors := []string{"#2f7de1", "#d84949", "#dfae3f", "#34a276", "#8b5cf6", "#e879f9"}
			defaultColor = actorColors[actorCount%len(actorColors)]
		}
		item := map[string]any{"id": operation.ID, "name": name, "kind": operation.Kind, "primitive": primitive, "transform": map[string]any{"position": cloudAgentPrevisVec3(position), "rotation": cloudAgentPrevisVec3(rotation), "scale": cloudAgentPrevisVec3(scale)}, "color": defaultColor, "visible": true, "castShadow": true, "receiveShadow": true, "keyframes": []any{}}
		if operation.Color != nil {
			item["color"] = *operation.Color
		}
		if operation.Visible != nil {
			item["visible"] = *operation.Visible
		}
		if operation.Pose != "" {
			item["pose"] = operation.Pose
		}
		if operation.Kind == "actor" && operation.Pose == "" {
			item["pose"] = "stand"
		}
		if operation.Kind == "actor" {
			item["archetype"] = "adult"
			item["boneTracks"] = []any{}
			item["boneOverrides"] = map[string]any{}
			item["motionClips"] = []any{}
		}
		if operation.Archetype != "" {
			validArchetypes := map[string]bool{"adult": true, "child": true, "elderly": true, "man": true, "woman": true, "monster": true}
			if !validArchetypes[operation.Archetype] {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("archetype 值不受支持")
			}
			item["archetype"] = operation.Archetype
		}
		if operation.ParentID != nil && *operation.ParentID != "" {
			item["parentId"] = *operation.ParentID
		}
		if err := cloudAgentPrevisApplyCharacterBinding(item, operation); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		items = append(items, item)
		summary = fmt.Sprintf("新增对象《%s》", name)
	case "object_update":
		if existing == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("要更新的对象不存在")
		}
		if err := cloudAgentPrevisApplyName(existing, operation.Name, "对象名称"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.Color != nil {
			if err := cloudAgentPrevisValidateColor(*operation.Color, "对象颜色"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			existing["color"] = *operation.Color
		}
		if operation.Visible != nil {
			existing["visible"] = *operation.Visible
		}
		if operation.Pose != "" {
			if err := cloudAgentPrevisValidatePose(operation.Pose); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			existing["pose"] = operation.Pose
		}
		if operation.ParentID != nil {
			if *operation.ParentID == "" {
				delete(existing, "parentId")
			} else {
				if err := validateCloudAgentID(*operation.ParentID, "对象 parentId", 80); err != nil {
					return cloudAgentApprovalPreviewItem{}, err
				}
				existing["parentId"] = *operation.ParentID
			}
		}
		if err := cloudAgentPrevisApplyCharacterBinding(existing, operation); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.Params != nil {
			if stringValue(existing["kind"]) != "prop" {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("params 只适用于 kind=prop 的参数化组件")
			}
			base, _ := existing["params"].(map[string]any)
			params, err := cloudAgentPrevisNormalizeParams(stringValue(existing["propId"]), base, operation.Params)
			if err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			existing["params"] = params
		}
		if operation.Variant != nil {
			if stringValue(existing["kind"]) != "prop" || *operation.Variant < 0 || *operation.Variant > 7 {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("variant 只适用于目录道具，范围 0-7")
			}
			existing["variant"] = *operation.Variant
		}
		if operation.LayoutTemplate != "" || operation.Seed != nil || operation.Size != nil || operation.Density != nil || operation.Crowd != nil {
			layout, _ := existing["layout"].(map[string]any)
			if stringValue(existing["kind"]) != "layout" || layout == nil {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("布景参数只适用于 kind=layout 对象")
			}
			next := make(map[string]any, len(layout))
			for key, value := range layout {
				next[key] = value
			}
			cloudAgentPrevisMergeLayout(next, operation)
			// 参数变化后实例序号重排，已拆出的序号失效。
			delete(next, "removed")
			if err := cloudAgentPrevisValidateLayout(next); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			existing["layout"] = next
		}
		if err := cloudAgentPrevisApplyTransform(existing, operation); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		summary = fmt.Sprintf("修改对象《%s》", stringValue(existing["name"]))
	case "object_remove":
		if existing == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("要删除的对象不存在")
		}
		for _, candidate := range items {
			if stringValue(candidate["parentId"]) == operation.ID {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("存在子对象时不能删除父对象")
			}
		}
		for i, candidate := range items {
			if stringValue(candidate["id"]) == operation.ID {
				items = append(items[:i], items[i+1:]...)
				break
			}
		}
		summary = fmt.Sprintf("删除对象《%s》", stringValue(existing["name"]))
	default:
		return cloudAgentApprovalPreviewItem{}, nil
	}
	*objects = items
	nodeTitle := stringValue(existing["name"])
	if nodeTitle == "" && addedTitle != "" {
		nodeTitle = addedTitle
	}
	if nodeTitle == "" && operation.Type == "object_add" {
		nodeTitle = "新对象"
		if operation.Name != nil {
			nodeTitle = *operation.Name
		}
	}
	return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: truncateRunes(nodeTitle, cloudAgentPrevisTextLimit), Summary: summary}, nil
}

func cloudAgentPrevisFindByID(items []map[string]any, id string) map[string]any {
	for _, item := range items {
		if stringValue(item["id"]) == id {
			return item
		}
	}
	return nil
}

func cloudAgentPrevisApplyPatchOperation(scene map[string]any, operation cloudAgentPrevisPatchOperation, index int) (cloudAgentApprovalPreviewItem, error) {
	if err := cloudAgentPrevisValidateText(operation.Type, fmt.Sprintf("operations[%d].type", index), 40, true); err != nil {
		return cloudAgentApprovalPreviewItem{}, err
	}
	if err := validateCloudAgentID(operation.ID, fmt.Sprintf("operations[%d].id", index), 80); err != nil {
		return cloudAgentApprovalPreviewItem{}, err
	}
	if (operation.Type == "scene_update" || operation.Type == "world_update") && operation.ID != stringValue(scene["id"]) {
		return cloudAgentApprovalPreviewItem{}, BadAuthRequest(operation.Type + " 的 id 必须是当前场景 ID")
	}
	objects, cameras, lights, shots := creationMaps(scene["objects"]), creationMaps(scene["cameras"]), creationMaps(scene["lights"]), creationMaps(scene["shots"])
	switch operation.Type {
	case "scene_update":
		if operation.Title != nil {
			if err := cloudAgentPrevisValidateText(*operation.Title, "场景标题", cloudAgentPrevisTextLimit, true); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			scene["title"] = *operation.Title
		}
		if operation.Background != nil {
			if err := cloudAgentPrevisValidateColor(*operation.Background, "场景背景色"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			scene["background"] = *operation.Background
		}
		if operation.EnvironmentIntensity != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.EnvironmentIntensity, "environmentIntensity", 0, 100); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			scene["environmentIntensity"] = *operation.EnvironmentIntensity
		}
		if operation.GridVisible != nil {
			scene["gridVisible"] = *operation.GridVisible
		}
		if operation.ActiveShotID != nil {
			if *operation.ActiveShotID == "" {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("activeShotId 不能为空")
			}
			if err := validateCloudAgentID(*operation.ActiveShotID, "activeShotId", 80); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			scene["activeShotId"] = *operation.ActiveShotID
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: stringValue(scene["id"]), NodeTitle: stringValue(scene["title"]), Summary: "修改场景级设置"}, nil
	case "world_update":
		summary, err := cloudAgentPrevisApplyWorld(scene, operation)
		if err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: stringValue(scene["id"]), NodeTitle: stringValue(scene["title"]), Summary: summary}, nil
	case "actor_travel":
		object := cloudAgentPrevisFindByID(objects, operation.ID)
		if object == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标演员不存在")
		}
		summary, err := cloudAgentPrevisApplyActorTravel(scene, object, operation)
		if err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		scene["objects"] = objects
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: truncateRunes(stringValue(object["name"]), cloudAgentPrevisTextLimit), Summary: summary}, nil
	case "camera_move", "camera_move_remove":
		camera := cloudAgentPrevisFindByID(cameras, operation.ID)
		if camera == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标摄影机不存在；camera_move 的 id 是摄影机 ID")
		}
		summary, err := cloudAgentPrevisApplyCameraMove(scene, camera, operation)
		if err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: truncateRunes(stringValue(camera["name"]), cloudAgentPrevisTextLimit), Summary: summary}, nil
	case "object_array_add":
		if err := validateCloudAgentID(operation.ID, fmt.Sprintf("operations[%d].id", index), 72); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		item, err := cloudAgentPrevisApplyArrayAdd(&objects, operation, index)
		if err == nil {
			scene["objects"] = objects
		}
		return item, err
	case "object_add", "object_update", "object_remove":
		item, err := cloudAgentPrevisApplyObjectPatch(&objects, operation, index)
		if err == nil {
			scene["objects"] = objects
		}
		return item, err
	case "actor_motion_add", "actor_motion_remove":
		object := cloudAgentPrevisFindByID(objects, operation.ID)
		if object == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标对象不存在")
		}
		if err := cloudAgentPrevisApplyActorMotion(object, operation, cloudAgentPrevisShotDuration(scene)); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		scene["objects"] = objects
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(object["name"]), Summary: fmt.Sprintf("修改演员《%s》的动作", stringValue(object["name"]))}, nil
	case "object_motion_path_set", "object_motion_path_clear":
		// 路径可以给演员、道具，也可以给摄影机（运镜路径）。
		item := cloudAgentPrevisFindByID(objects, operation.ID)
		locked := item != nil && (stringValue(item["kind"]) == "actor" || stringValue(item["primitive"]) == "character" || stringValue(item["kind"]) == "layout")
		if item == nil {
			item = cloudAgentPrevisFindByID(cameras, operation.ID)
		}
		if item == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标对象或摄影机不存在")
		}
		summary := fmt.Sprintf("清除《%s》的路径动画", stringValue(item["name"]))
		if operation.Type == "object_motion_path_set" {
			var err error
			if summary, err = cloudAgentPrevisSetMotionPath(scene, item, operation, cloudAgentPrevisShotDuration(scene), locked); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
		} else {
			delete(item, "motionPath")
			item["keyframes"] = []map[string]any{}
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(item["name"]), Summary: summary}, nil
	case "object_keyframe_upsert", "object_keyframe_remove":
		object := cloudAgentPrevisFindByID(objects, operation.ID)
		if object == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标对象不存在")
		}
		duration := cloudAgentPrevisShotDuration(scene)
		var err error
		if operation.Type == "object_keyframe_upsert" {
			err = cloudAgentPrevisUpsertKeyframe(object, operation, duration)
		} else {
			err = cloudAgentPrevisRemoveKeyframe(object, operation)
		}
		if err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		scene["objects"] = objects
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(object["name"]), Summary: fmt.Sprintf("修改对象《%s》的动画", stringValue(object["name"]))}, nil
	case "shot_add":
		if cloudAgentPrevisFindByID(shots, operation.ID) != nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增镜头 ID 已存在")
		}
		cameraID := ""
		if operation.CameraID != nil {
			if err := validateCloudAgentID(*operation.CameraID, "摄影机 ID", 80); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			cameraID = *operation.CameraID
		} else if len(cameras) > 0 {
			cameraID = stringValue(cameras[0]["id"])
		}
		if cloudAgentPrevisFindByID(cameras, cameraID) == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增镜头必须引用现有摄影机")
		}
		name := "新镜头"
		if operation.Name != nil {
			name = *operation.Name
		}
		if err := cloudAgentPrevisValidateText(name, "镜头名称", cloudAgentPrevisTextLimit, true); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		duration, fps := 5.0, 24
		if operation.Duration != nil {
			duration = *operation.Duration
		}
		if operation.FPS != nil {
			fps = *operation.FPS
		}
		if err := cloudAgentPrevisFiniteInRange(duration, "镜头时长", 0.1, 60); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if fps < 1 || fps > 60 {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("镜头帧率超出限制")
		}
		shotSize, cameraMove := operation.ShotSize, operation.CameraMove
		if shotSize == "" {
			shotSize = "medium"
		}
		if cameraMove == "" {
			cameraMove = "static"
		}
		if err := cloudAgentPrevisValidateEnum(shotSize, "镜头景别", "extreme_wide", "wide", "full", "medium", "close_up", "extreme_close_up"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if err := cloudAgentPrevisValidateEnum(cameraMove, "镜头运镜", "static", "push_in", "pull_out", "pan_left", "pan_right", "tilt_up", "tilt_down", "orbit_left", "orbit_right", "handheld"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		shot := map[string]any{"id": operation.ID, "name": name, "cameraId": cameraID, "duration": duration, "fps": fps, "shotSize": shotSize, "cameraMove": cameraMove, "prompt": "", "cuts": []any{}}
		if operation.AspectRatio != "" {
			if err := cloudAgentPrevisValidateEnum(operation.AspectRatio, "镜头画幅 aspectRatio", cloudAgentPrevisAspectRatios...); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["aspectRatio"] = operation.AspectRatio
		}
		if operation.Prompt != nil {
			if err := cloudAgentPrevisValidateText(*operation.Prompt, "镜头提示词", 2000, false); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["prompt"] = *operation.Prompt
		}
		scene["shots"] = append(shots, shot)
		if stringValue(scene["activeShotId"]) == "" {
			scene["activeShotId"] = operation.ID
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: name, Summary: fmt.Sprintf("新增镜头《%s》", name)}, nil
	case "shot_update", "shot_remove":
		shot := cloudAgentPrevisFindByID(shots, operation.ID)
		if shot == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标镜头不存在")
		}
		if operation.Type == "shot_remove" {
			if len(shots) <= 1 {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("世界引擎场景至少保留一个镜头")
			}
			next := make([]map[string]any, 0, len(shots)-1)
			for _, item := range shots {
				if stringValue(item["id"]) != operation.ID {
					next = append(next, item)
				}
			}
			scene["shots"] = next
			if stringValue(scene["activeShotId"]) == operation.ID {
				scene["activeShotId"] = stringValue(next[0]["id"])
			}
			return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(shot["name"]), Summary: fmt.Sprintf("删除镜头《%s》", stringValue(shot["name"]))}, nil
		}
		if err := cloudAgentPrevisApplyName(shot, operation.Name, "镜头名称"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.CameraID != nil {
			if err := validateCloudAgentID(*operation.CameraID, "摄影机 ID", 80); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			if cloudAgentPrevisFindByID(cameras, *operation.CameraID) == nil {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("镜头引用的摄影机不存在")
			}
			shot["cameraId"] = *operation.CameraID
		}
		if operation.Duration != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.Duration, "镜头时长", 0.1, 60); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["duration"] = *operation.Duration
		}
		if operation.FPS != nil {
			if *operation.FPS < 1 || *operation.FPS > 60 {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("镜头帧率超出限制")
			}
			shot["fps"] = *operation.FPS
		}
		if operation.ShotSize != "" {
			if err := cloudAgentPrevisValidateEnum(operation.ShotSize, "镜头景别", "extreme_wide", "wide", "full", "medium", "close_up", "extreme_close_up"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["shotSize"] = operation.ShotSize
		}
		if operation.AspectRatio != "" {
			if err := cloudAgentPrevisValidateEnum(operation.AspectRatio, "镜头画幅 aspectRatio", cloudAgentPrevisAspectRatios...); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["aspectRatio"] = operation.AspectRatio
		}
		if operation.CameraMove != "" {
			if err := cloudAgentPrevisValidateEnum(operation.CameraMove, "镜头运镜", "static", "push_in", "pull_out", "pan_left", "pan_right", "tilt_up", "tilt_down", "orbit_left", "orbit_right", "handheld"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["cameraMove"] = operation.CameraMove
		}
		if operation.Prompt != nil {
			if err := cloudAgentPrevisValidateText(*operation.Prompt, "镜头提示词", 2000, false); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			shot["prompt"] = *operation.Prompt
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(shot["name"]), Summary: fmt.Sprintf("修改镜头《%s》", stringValue(shot["name"]))}, nil
	case "camera_keyframe_upsert", "camera_keyframe_remove":
		camera := cloudAgentPrevisFindByID(cameras, operation.ID)
		if camera == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标摄影机不存在")
		}
		duration := cloudAgentPrevisShotDuration(scene)
		var err error
		if operation.Type == "camera_keyframe_upsert" {
			err = cloudAgentPrevisUpsertKeyframe(camera, operation, duration)
		} else {
			err = cloudAgentPrevisRemoveKeyframe(camera, operation)
		}
		if err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(camera["name"]), Summary: fmt.Sprintf("修改摄影机《%s》的动画", stringValue(camera["name"]))}, nil
	case "camera_add":
		if cloudAgentPrevisFindByID(cameras, operation.ID) != nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增摄影机 ID 已存在")
		}
		name := "摄影机"
		if operation.Name != nil {
			name = *operation.Name
		}
		if err := cloudAgentPrevisValidateText(name, "摄影机名称", cloudAgentPrevisTextLimit, true); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		camPos := []float64{4.8, 2.7, 6.8}
		camRot := []float64{0, 0, 0}
		camScale := []float64{1, 1, 1}
		camTarget := []float64{0, 1, 0}
		if operation.Position != nil {
			camPos = *operation.Position
		}
		if operation.Rotation != nil {
			camRot = *operation.Rotation
		}
		if operation.Scale != nil {
			camScale = *operation.Scale
		}
		if operation.Target != nil {
			camTarget = *operation.Target
		}
		if err := cloudAgentPrevisValidateVec3(camPos, "摄影机 position"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if err := cloudAgentPrevisValidateVec3(camTarget, "摄影机 target"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		focalLength := 35.0
		if operation.FocalLength != nil {
			focalLength = *operation.FocalLength
		}
		if err := cloudAgentPrevisFiniteInRange(focalLength, "摄影机焦段", 1, 300); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		fov := cloudAgentPrevisFocalToFov(focalLength)
		newCamera := map[string]any{
			"id": operation.ID, "name": name,
			"transform": map[string]any{"position": cloudAgentPrevisVec3(camPos), "rotation": cloudAgentPrevisVec3(camRot), "scale": cloudAgentPrevisVec3(camScale)},
			"target":    cloudAgentPrevisVec3(camTarget), "focalLength": focalLength, "fov": fov,
			"aperture": 2.8, "focusDistance": 5.0, "near": 0.05, "far": 500.0, "keyframes": []any{},
		}
		scene["cameras"] = append(cameras, newCamera)
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: name, Summary: fmt.Sprintf("新增摄影机《%s》", name)}, nil
	case "camera_update", "camera_remove":
		camera := cloudAgentPrevisFindByID(cameras, operation.ID)
		if camera == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标摄影机不存在")
		}
		if operation.Type == "camera_remove" {
			if len(cameras) <= 1 {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("世界引擎场景至少保留一台摄影机")
			}
			for _, shot := range shots {
				if stringValue(shot["cameraId"]) == operation.ID {
					return cloudAgentApprovalPreviewItem{}, BadAuthRequest("摄影机仍被镜头引用，不能删除")
				}
			}
			next := make([]map[string]any, 0, len(cameras)-1)
			for _, item := range cameras {
				if stringValue(item["id"]) != operation.ID {
					next = append(next, item)
				}
			}
			scene["cameras"] = next
			return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(camera["name"]), Summary: fmt.Sprintf("删除摄影机《%s》", stringValue(camera["name"]))}, nil
		}
		if err := cloudAgentPrevisApplyName(camera, operation.Name, "摄影机名称"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.FocalLength != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.FocalLength, "摄影机焦段", 1, 300); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			camera["focalLength"] = *operation.FocalLength
			// 焦段与 fov 必须同时写：只改焦段时旧客户端仍按 fov 取景，画面会不变。
			camera["fov"] = cloudAgentPrevisFocalToFov(*operation.FocalLength)
		}
		if operation.Target != nil {
			if err := cloudAgentPrevisValidateVec3(*operation.Target, "target"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			camera["target"] = cloudAgentPrevisVec3(*operation.Target)
		}
		if err := cloudAgentPrevisApplyTransform(camera, operation); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(camera["name"]), Summary: fmt.Sprintf("修改摄影机《%s》", stringValue(camera["name"]))}, nil
	case "light_add", "light_update", "light_remove":
		if operation.Type == "light_add" {
			if cloudAgentPrevisFindByID(lights, operation.ID) != nil {
				return cloudAgentApprovalPreviewItem{}, BadAuthRequest("新增灯光 ID 已存在")
			}
			name := "新灯光"
			if operation.Name != nil {
				name = *operation.Name
			}
			if err := cloudAgentPrevisValidateText(name, "灯光名称", cloudAgentPrevisTextLimit, true); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			lightType := "point"
			if operation.LightType != nil {
				lightType = *operation.LightType
			}
			if err := cloudAgentPrevisValidateEnum(lightType, "灯光类型", "directional", "point", "spot", "ambient"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			position, rotation, scale := []float64{0, 3, 0}, []float64{0, 0, 0}, []float64{1, 1, 1}
			if operation.Position != nil {
				position = *operation.Position
			}
			if operation.Rotation != nil {
				rotation = *operation.Rotation
			}
			if operation.Scale != nil {
				scale = *operation.Scale
			}
			if err := cloudAgentPrevisValidateVec3(position, "position"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			if err := cloudAgentPrevisValidateVec3(rotation, "rotation"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			if err := cloudAgentPrevisValidateVec3(scale, "scale"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			intensity := 1.0
			if operation.Intensity != nil {
				intensity = *operation.Intensity
			}
			if err := cloudAgentPrevisFiniteInRange(intensity, "灯光强度", 0, 100); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			angle, penumbra := math.Pi/4, 0.35
			if operation.Angle != nil {
				angle = *operation.Angle
			}
			if operation.Penumbra != nil {
				penumbra = *operation.Penumbra
			}
			if err := cloudAgentPrevisFiniteInRange(angle, "灯光角度", 0, 6.29); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			if err := cloudAgentPrevisFiniteInRange(penumbra, "灯光 penumbra", 0, 1); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			color := "#ffffff"
			if operation.Color != nil {
				if err := cloudAgentPrevisValidateColor(*operation.Color, "灯光颜色"); err != nil {
					return cloudAgentApprovalPreviewItem{}, err
				}
				color = *operation.Color
			}
			castShadow := lightType != "ambient"
			if operation.CastShadow != nil {
				castShadow = *operation.CastShadow
			}
			light := map[string]any{"id": operation.ID, "name": name, "type": lightType, "transform": map[string]any{"position": cloudAgentPrevisVec3(position), "rotation": cloudAgentPrevisVec3(rotation), "scale": cloudAgentPrevisVec3(scale)}, "color": color, "intensity": intensity, "angle": angle, "penumbra": penumbra, "castShadow": castShadow}
			scene["lights"] = append(lights, light)
			return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: name, Summary: fmt.Sprintf("新增灯光《%s》", name)}, nil
		}
		light := cloudAgentPrevisFindByID(lights, operation.ID)
		if light == nil {
			return cloudAgentApprovalPreviewItem{}, BadAuthRequest("目标灯光不存在")
		}
		if operation.Type == "light_remove" {
			next := make([]map[string]any, 0, len(lights)-1)
			for _, item := range lights {
				if stringValue(item["id"]) != operation.ID {
					next = append(next, item)
				}
			}
			scene["lights"] = next
			return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(light["name"]), Summary: fmt.Sprintf("删除灯光《%s》", stringValue(light["name"]))}, nil
		}
		if err := cloudAgentPrevisApplyName(light, operation.Name, "灯光名称"); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		if operation.LightType != nil {
			if err := cloudAgentPrevisValidateEnum(*operation.LightType, "灯光类型", "directional", "point", "spot", "ambient"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			light["type"] = *operation.LightType
		}
		if operation.Intensity != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.Intensity, "灯光强度", 0, 100); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			light["intensity"] = *operation.Intensity
		}
		if operation.Color != nil {
			if err := cloudAgentPrevisValidateColor(*operation.Color, "灯光颜色"); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			light["color"] = *operation.Color
		}
		if operation.Angle != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.Angle, "灯光角度", 0, 6.29); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			light["angle"] = *operation.Angle
		}
		if operation.Penumbra != nil {
			if err := cloudAgentPrevisFiniteInRange(*operation.Penumbra, "灯光 penumbra", 0, 1); err != nil {
				return cloudAgentApprovalPreviewItem{}, err
			}
			light["penumbra"] = *operation.Penumbra
		}
		if operation.CastShadow != nil {
			light["castShadow"] = *operation.CastShadow
		}
		if err := cloudAgentPrevisApplyTransform(light, operation); err != nil {
			return cloudAgentApprovalPreviewItem{}, err
		}
		return cloudAgentApprovalPreviewItem{Operation: operation.Type, NodeID: operation.ID, NodeTitle: stringValue(light["name"]), Summary: fmt.Sprintf("修改灯光《%s》", stringValue(light["name"]))}, nil
	default:
		return cloudAgentApprovalPreviewItem{}, BadAuthRequest("不支持的世界引擎语义操作")
	}
}

func applyCloudAgentPrevisMutation(repo *repository.Repository, userID, canvasID string, call cloudAgentCall, policy RuntimePolicySetting, recorder ...cloudAgentMutationRecorder) (any, error) {
	var plan *cloudAgentPrevisMutationPlan
	var err error
	switch call.Function.Name {
	case "previs_scene_create":
		plan, err = prepareCloudAgentPrevisSceneCreate(repo, userID, canvasID, call)
	case "previs_apply_patch":
		plan, err = prepareCloudAgentPrevisApplyPatch(repo, userID, canvasID, call)
	default:
		return nil, BadAuthRequest("不支持的世界引擎写工具")
	}
	if err != nil {
		return nil, err
	}
	if err = saveCloudAgentDocument(repo, plan.Canvas, plan.Document, policy); err != nil {
		return nil, err
	}
	appliedPreview := cloudAgentCanvasAppliedPreview(plan.Preview)
	afterCanvasHash := cloudAgentCanvasHash(plan.Document)
	afterSceneHash := plan.ResultSnapshotHash
	var reviews []map[string]any
	if scene, ok := findPrevisScene(creationMaps(plan.Document["previsScenes"]), plan.SceneID); ok {
		afterSceneHash = creationHash(scene)
		reviews = cloudAgentPrevisShotReviews(scene)
	}
	if len(recorder) > 0 && recorder[0] != nil {
		if err := recorder[0](repo, cloudAgentMutationInput{UserID: userID, CanvasID: canvasID, StepID: call.ID, Operation: plan.Operation, BeforeSnapshotHash: plan.BeforeSnapshotHash, AfterSnapshotHash: afterCanvasHash, BeforeJSON: plan.BeforeJSON, Preview: &appliedPreview}); err != nil {
			return nil, err
		}
	}
	resultSnapshotHash := afterSceneHash
	if resultSnapshotHash == "" {
		resultSnapshotHash = afterCanvasHash
	}
	result := map[string]any{"canvasId": canvasID, "sceneId": plan.SceneID, "nodeId": plan.NodeID, "shotId": plan.ShotID, "snapshotHash": resultSnapshotHash, "canvasSnapshotHash": afterCanvasHash, "committed": true, "summary": appliedPreview.Description, "preview": appliedPreview}
	if len(reviews) > 0 {
		result["review"] = reviews
		result["reviewGuide"] = cloudAgentPrevisReviewGuide
	}
	return result, nil
}

// cloudAgentPrevisAspectRatios 与前端 PREVIS_ASPECT_RATIOS（previs-optics.ts）同序；auto 跟随视口，未设置时按 9:16。
var cloudAgentPrevisAspectRatios = []string{"auto", "2.39:1", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}

// cloudAgentPrevisMotionIDs 与前端 PREVIS_MOTIONS（previs-motion.ts）一一对应。
var cloudAgentPrevisMotionIDs = []string{"idle", "walk", "run", "talk", "wave", "nod", "shake_head", "look_around", "point", "phone_call", "sit_idle", "clap", "fight_idle", "punch", "jump", "fall", "cry", "cheer", "slap", "hold_hand", "hit_react"}

const cloudAgentPrevisMaxActorMotions = 32

// cloudAgentPrevisApplyActorMotion 在演员时间轴上插入/删除程序化动作片段。移动步态由位移自动推导，不需要写 walk/run。
func cloudAgentPrevisApplyActorMotion(object map[string]any, operation cloudAgentPrevisPatchOperation, duration float64) error {
	if stringValue(object["kind"]) != "actor" && stringValue(object["primitive"]) != "character" {
		return BadAuthRequest("只有演员可以添加动作")
	}
	motions := creationMaps(object["motions"])
	if operation.Type == "actor_motion_remove" {
		if operation.KeyframeID == nil || *operation.KeyframeID == "" {
			return BadAuthRequest("删除动作需要用 keyframeId 传动作 id")
		}
		filtered := make([]map[string]any, 0, len(motions))
		for _, item := range motions {
			if stringValue(item["id"]) != *operation.KeyframeID {
				filtered = append(filtered, item)
			}
		}
		if len(filtered) == len(motions) {
			return BadAuthRequest("目标动作不存在")
		}
		object["motions"] = filtered
		return nil
	}
	if err := cloudAgentPrevisValidateEnum(operation.Motion, "动作", cloudAgentPrevisMotionIDs...); err != nil {
		return err
	}
	if len(motions) >= cloudAgentPrevisMaxActorMotions {
		return BadAuthRequest("单个演员最多32个动作片段")
	}
	start := 0.0
	if operation.Time != nil {
		start = *operation.Time
	}
	if err := cloudAgentPrevisFiniteInRange(start, "动作开始时间", 0, duration); err != nil {
		return err
	}
	length := math.Max(0.2, duration-start)
	if operation.Duration != nil {
		length = *operation.Duration
	}
	if err := cloudAgentPrevisFiniteInRange(length, "动作时长", 0.2, 60); err != nil {
		return err
	}
	intensity := 1.0
	if operation.Intensity != nil {
		intensity = *operation.Intensity
	}
	if err := cloudAgentPrevisFiniteInRange(intensity, "动作幅度", 0.2, 2); err != nil {
		return err
	}
	id := fmt.Sprintf("%s-motion-%d", stringValue(object["id"]), len(motions)+1)
	if operation.KeyframeID != nil && *operation.KeyframeID != "" {
		if err := validateCloudAgentID(*operation.KeyframeID, "动作 id", 120); err != nil {
			return err
		}
		id = *operation.KeyframeID
	}
	for _, item := range motions {
		if stringValue(item["id"]) == id {
			return BadAuthRequest("动作 id 已存在")
		}
	}
	object["motions"] = append(motions, map[string]any{"id": id, "motion": operation.Motion, "start": start, "duration": length, "intensity": intensity})
	return nil
}
