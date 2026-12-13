import type { VideoCapabilityConfig } from "@/lib/model-capabilities";
import { isSeedanceVideoConfig } from "@/lib/seedance-video";
import type { AiConfig } from "@/stores/use-config-store";

const SEEDANCE_MIN_REFERENCE_VIDEO_MS = 2000;

/**
 * 解析当前视频模型对单段参考视频的最短时长要求（毫秒）。
 * 优先读取模型能力声明 `references.minVideoDurationSeconds`，
 * 仅在未声明时才回退到 Seedance 协议契约的 2 秒下限，避免业务层散落按模型名硬编码判断。
 */
export function videoReferenceMinDurationMs(config: AiConfig | Pick<AiConfig, "model" | "videoModel" | "baseUrl">, references?: Pick<VideoCapabilityConfig["references"], "minVideoDurationSeconds">): number {
    const declaredSeconds = references?.minVideoDurationSeconds;
    if (typeof declaredSeconds === "number" && Number.isFinite(declaredSeconds) && declaredSeconds > 0) {
        return Math.round(declaredSeconds * 1000);
    }
    return isSeedanceVideoConfig(config) ? SEEDANCE_MIN_REFERENCE_VIDEO_MS : 0;
}

/**
 * 校验单段或多段参考视频是否满足当前模型的最短时长限制。
 */
export function videoReferenceMinDurationError(config: AiConfig | Pick<AiConfig, "model" | "videoModel" | "baseUrl">, durationsMs: number | readonly number[], references?: Pick<VideoCapabilityConfig["references"], "minVideoDurationSeconds">): string {
    const minMs = videoReferenceMinDurationMs(config, references);
    if (minMs <= 0) return "";
    const list = typeof durationsMs === "number" ? [durationsMs] : durationsMs;
    const violated = typeof durationsMs === "number" ? durationsMs < minMs : list.some((duration) => duration > 0 && duration < minMs);
    if (!violated) return "";
    const seconds = Number((minMs / 1000).toFixed(2));
    if (isSeedanceVideoConfig(config) && minMs === SEEDANCE_MIN_REFERENCE_VIDEO_MS) {
        return "Seedance 参考视频单段至少 2 秒，请扩大截取范围";
    }
    return `参考视频单段至少 ${seconds} 秒，请扩大截取范围`;
}
