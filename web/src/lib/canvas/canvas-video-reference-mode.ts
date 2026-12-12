import { inferVideoOperation, type ModelInputSummary } from "@/lib/model-selection";
import { CanvasNodeType, type CanvasNodeData, type CanvasNodeMetadata, type CanvasVideoReferenceMode } from "@/types/canvas";
import { isCanvasWorkflowProvider } from "./canvas-workflow";

export function usesProjectedVideoReferences(node: CanvasNodeData | undefined) {
    const metadata = node?.metadata;
    return metadata?.dramaRef?.kind === "segment" && !metadata.videoReferenceMode && Boolean(metadata.videoStartFrameNodeId || metadata.videoEndFrameNodeId);
}

const STANDARD_VIDEO_REFERENCE_OPERATIONS = new Set(["text_to_video", "reference_to_video", "image_to_video", "audio_to_video"]);
const NON_SWITCHABLE_VIDEO_OPERATIONS = new Set(["inpaint", "concat", "enhance", "depth", "compare_versions"]);

export function canvasVideoReferenceMode(node: CanvasNodeData | undefined, _hasMedia: boolean): CanvasVideoReferenceMode | undefined {
    if (node?.type !== CanvasNodeType.Video || isCanvasWorkflowProvider(node.metadata)) return undefined;
    const { videoReferenceMode, videoEditOperation, videoStartFrameNodeId, videoEndFrameNodeId } = node.metadata ?? {};
    if (videoEditOperation && NON_SWITCHABLE_VIDEO_OPERATIONS.has(videoEditOperation)) return undefined;
    if (videoReferenceMode === "frames" || videoReferenceMode === "text" || videoReferenceMode === "all") return videoReferenceMode;
    if (usesProjectedVideoReferences(node)) return "all";
    if (!videoReferenceMode && videoEditOperation !== "reference_to_video" && (videoStartFrameNodeId || videoEndFrameNodeId)) return "frames";
    // 新建视频节点默认采用「全能参考」，同时支持随时切换到文生视频、首尾帧或模型配置的其他模式。
    return "all";
}

export function canvasVideoOperation(node: CanvasNodeData | undefined, input: ModelInputSummary) {
    const hasVisual = input.imageCount + input.characterCount + input.videoCount > 0;
    const hasAudio = input.audioCount > 0;
    const mode = canvasVideoReferenceMode(node, hasVisual || hasAudio);
    if (!mode) return node?.metadata?.videoEditOperation;
    if (usesProjectedVideoReferences(node)) return inferVideoOperation(input);
    const explicitOp = node?.metadata?.videoEditOperation;
    // 用户选择了模型配置的扩展生成模式（如 video_to_video / extend / camera_motion / style_transfer 等）时原样透传。
    if (explicitOp && !STANDARD_VIDEO_REFERENCE_OPERATIONS.has(explicitOp) && mode === "all") return explicitOp;
    return videoReferenceOperation(mode, hasVisual, hasAudio);
}

export function videoReferenceOperation(mode: CanvasVideoReferenceMode, hasVisual: boolean, hasAudio = false) {
    if (mode === "text") return "text_to_video";
    if (mode === "frames") return "image_to_video";
    if (hasVisual) return "reference_to_video";
    if (hasAudio) return "audio_to_video";
    return "text_to_video";
}

export function canvasVideoFrameIssue(metadata: CanvasNodeMetadata | undefined, imageIds: readonly string[]) {
    const start = metadata?.videoStartFrameNodeId;
    const end = metadata?.videoEndFrameNodeId;
    if (!start && (!end || metadata?.videoReferenceMode === "frames")) return "请选择首帧图片";
    if (start && !imageIds.includes(start)) return "首帧图片已断开，请重新选择";
    if (end && !imageIds.includes(end)) return "尾帧图片已断开，请重新选择或移除尾帧";
    if (start && start === end) return "首帧和尾帧不能使用同一张图片";
    return "";
}

export function videoMediaMentionIssue(mode: "text" | "frames") {
    return mode === "frames" ? "提示词引用了首尾帧以外的素材，请调整引用或切换到全能参考" : "文生视频不使用媒体引用，请移除提示词中的媒体引用或切换到全能参考";
}
