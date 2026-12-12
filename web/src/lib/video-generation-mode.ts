import type { VideoCapabilityConfig } from "@/lib/model-capabilities";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { groupModelsByDisplayName } from "@/lib/model-selection";
import { selectableModelsByCapability, type AiConfig } from "@/stores/use-config-store";
import type { CanvasVideoReferenceMode } from "@/types/canvas";

/** 仅用于画布后处理工具（画质增强、深度估计、视频拼接）的操作，不进入生成模式选项。 */
const NON_GENERATION_VIDEO_OPERATIONS = new Set(["enhance", "depth", "concat", "compare_versions"]);

/** 常用视频生成模式的展示排序：全能参考永远排第一位作为默认推荐。 */
const VIDEO_MODE_ORDER = ["reference_to_video", "text_to_video", "image_to_video", "audio_to_video", "video_to_video", "extend", "camera_motion", "style_transfer", "inpaint", "replace_element"] as const;

export type VideoGenerationModeOption = {
    operation: string;
    label: string;
    shortLabel: string;
    description: string;
    /** 映射到画布节点的三段参考语义；非三段模式（如 extend / video_to_video）使用 "all" 保留全部连接输入。 */
    canvasMode: CanvasVideoReferenceMode;
    /** 是否要求图片首帧/尾帧槽位 */
    usesFrames: boolean;
    /** 是否忽略参考媒体 */
    textOnly: boolean;
};

export function videoGenerationModeMeta(operation: string, singleFrame = false): Omit<VideoGenerationModeOption, "operation"> {
    switch (operation) {
        case "reference_to_video":
            return {
                label: "全能参考",
                shortLabel: "全能参考",
                description: "支持图片、视频、音频多模态综合参考，无参考时自动按文生视频执行",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "text_to_video":
            return {
                label: "文生视频",
                shortLabel: "文生视频",
                description: "纯文字描述直接生成视频，不使用参考素材",
                canvasMode: "text",
                usesFrames: false,
                textOnly: true,
            };
        case "image_to_video":
            return {
                label: singleFrame ? "图生视频（首帧）" : "首尾帧",
                shortLabel: singleFrame ? "图生视频" : "首尾帧",
                description: singleFrame ? "上传或连接一张首帧图，驱动画面生成视频" : "指定首帧与尾帧图片，精准控制起止画面过渡",
                canvasMode: "frames",
                usesFrames: true,
                textOnly: false,
            };
        case "audio_to_video":
            return {
                label: "音频生视频",
                shortLabel: "音频参考",
                description: "以音频节奏、台词或配乐作为驱动生成视频",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "video_to_video":
            return {
                label: "视频生视频",
                shortLabel: "视频生视频",
                description: "基于参考视频进行风格重绘、动作延续或再创作",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "extend":
            return {
                label: "视频续写",
                shortLabel: "视频续写",
                description: "承接已有视频片段自然延展后续镜头",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "camera_motion":
            return {
                label: "运镜控制",
                shortLabel: "运镜控制",
                description: "按模型支持的镜头运动方式控制画面推拉摇移",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "style_transfer":
            return {
                label: "视频转绘",
                shortLabel: "视频转绘",
                description: "保留原始动作结构，将视频转换为目标视觉风格",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "inpaint":
            return {
                label: "视频局部重绘",
                shortLabel: "局部重绘",
                description: "修改视频局部区域内容并保持周围一致",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        case "replace_element":
            return {
                label: "主体替换",
                shortLabel: "主体替换",
                description: "替换视频中的指定人物或道具元素",
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        default: {
            const clean = operation.replace(/[_-]+/g, " ").trim() || "自定义模式";
            return {
                label: clean,
                shortLabel: clean,
                description: `模型配置支持的生成模式（${operation}）`,
                canvasMode: "all",
                usesFrames: false,
                textOnly: false,
            };
        }
    }
}

/**
 * 收集模型（或同名模型组）配置支持的全部视频生成模式：
 * 1. 自动去重并剔除后处理工具操作（enhance / depth / concat）；
 * 2. 若模型支持 reference_to_video，始终排在第一位作为默认推荐；
 * 3. 模型额外声明的其他自定义操作也会自动暴露，不被硬编码过滤。
 */
export function videoGenerationModeOptionsForProfile(profile?: VideoCapabilityConfig): VideoGenerationModeOption[] {
    const rawOps = (profile?.operations || []).map((item) => item.trim()).filter((item) => Boolean(item) && !NON_GENERATION_VIDEO_OPERATIONS.has(item));
    const unique = Array.from(new Set(rawOps));
    const fallbackOps = unique.length ? unique : ["reference_to_video", "text_to_video", "image_to_video"];
    const singleFrame = profile?.modeLimits?.image_to_video?.maxImages === 1;
    const rank = (op: string) => {
        const idx = VIDEO_MODE_ORDER.indexOf(op as (typeof VIDEO_MODE_ORDER)[number]);
        return idx >= 0 ? idx : VIDEO_MODE_ORDER.length + 1;
    };
    return fallbackOps
        .sort((a, b) => rank(a) - rank(b))
        .map((operation) => ({
            operation,
            ...videoGenerationModeMeta(operation, singleFrame),
        }));
}

/** 同名逻辑模型组可能把不同模式拆到多个子路由，合并全组支持的模式确保界面都能选到。 */
export function videoGenerationModeOptionsForModel(config: AiConfig, model: string): VideoGenerationModeOption[] {
    const allModels = selectableModelsByCapability(config, "video");
    const group = groupModelsByDisplayName(config, allModels).find((item) => item.models.includes(model));
    const targets = group?.models.length ? group.models : model ? [model] : [];
    const opSet = new Set<string>();
    let maxFrameImages = 0;
    for (const candidate of targets) {
        const video = modelCapabilityConfigFor(config, candidate).video;
        if (!video) continue;
        for (const op of video.operations || []) {
            const trimmed = op.trim();
            if (trimmed && !NON_GENERATION_VIDEO_OPERATIONS.has(trimmed)) opSet.add(trimmed);
        }
        const imgLimit = video.modeLimits?.image_to_video?.maxImages ?? video.references.maxImages;
        if (imgLimit > maxFrameImages) maxFrameImages = imgLimit;
    }
    if (!opSet.size) return videoGenerationModeOptionsForProfile(modelCapabilityConfigFor(config, model).video);
    const singleFrame = maxFrameImages === 1;
    const rank = (op: string) => {
        const idx = VIDEO_MODE_ORDER.indexOf(op as (typeof VIDEO_MODE_ORDER)[number]);
        return idx >= 0 ? idx : VIDEO_MODE_ORDER.length + 1;
    };
    return Array.from(opSet)
        .sort((a, b) => rank(a) - rank(b))
        .map((operation) => ({
            operation,
            ...videoGenerationModeMeta(operation, singleFrame),
        }));
}

/** 选定当前模型的默认视频生成模式：只要支持全能参考就默认 reference_to_video，否则取列表首项。 */
export function defaultVideoGenerationOperation(options: readonly VideoGenerationModeOption[], preferred?: string): string {
    if (preferred && options.some((item) => item.operation === preferred)) return preferred;
    if (options.some((item) => item.operation === "reference_to_video")) return "reference_to_video";
    return options[0]?.operation || "reference_to_video";
}

/**
 * 将用户选定的视频生成模式解析为实际下发给后端的任务 operation：
 * 在「全能参考」下若用户暂未上传任何参考素材，但当前模型同时支持文生视频，
 * 自动平滑降级为 text_to_video 执行，避免默认全能参考卡住纯文字生成。
 */
export function resolveEffectiveVideoSubmissionOperation(selectedOperation: string, counts: { imageCount: number; videoCount: number; audioCount: number }, supportedOperations?: readonly string[]): string {
    const hasVisual = counts.imageCount > 0 || counts.videoCount > 0;
    const hasAudio = counts.audioCount > 0;
    if (selectedOperation === "reference_to_video") {
        if (hasVisual) return "reference_to_video";
        if (hasAudio && (!supportedOperations || supportedOperations.includes("audio_to_video"))) return "audio_to_video";
        if (!hasAudio && (!supportedOperations || supportedOperations.includes("text_to_video"))) return "text_to_video";
        return "reference_to_video";
    }
    return selectedOperation;
}
