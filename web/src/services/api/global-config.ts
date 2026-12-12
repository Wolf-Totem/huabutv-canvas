import type { PublicAppearance } from "@/services/api/appearance";
import type { AuthSettings } from "@/services/api/auth";
import type { CanvasDrawingEngineSetting } from "@/lib/canvas/canvas-drawing-engine";
import type { FeatureAvailability, RuntimeLimits } from "@/stores/use-user-store";
import { ApiError, http, type BackendEnvelope } from "@/services/api/request";

export type GlobalConfigDefaults = {
    aspectRatios: string[];
    imageResolutions: string[];
    videoResolutions: string[];
    pagination: Record<string, number>;
};

export type GlobalConfigBootstrap = {
    revision: string;
    appearance: PublicAppearance;
    outboundUserAgent: string;
    auth: AuthSettings;
    features: FeatureAvailability;
    limits: RuntimeLimits;
    drawingEngine: CanvasDrawingEngineSetting;
    defaults: GlobalConfigDefaults;
};

export type GlobalConfigBootstrapResponse = { notModified: true; etag: string } | { notModified: false; etag: string; data: GlobalConfigBootstrap };

/**
 * 全站唯一全局配置聚合读取入口（GET /api/v1/config/bootstrap）。
 * 支持 ETag / If-None-Match 协商缓存，后台未改配置时返回 304 零负载。
 */
export async function fetchGlobalConfigBootstrap(options: { etag?: string; signal?: AbortSignal } = {}): Promise<GlobalConfigBootstrapResponse> {
    const response = await http.raw<BackendEnvelope<GlobalConfigBootstrap>>({
        url: "/v1/config/bootstrap",
        method: "get",
        session: "public",
        headers: options.etag ? { "If-None-Match": options.etag } : undefined,
        signal: options.signal,
        validateStatus: (status) => status === 200 || status === 304,
    });
    const responseEtag = String(response.headers?.etag || options.etag || "");
    if (response.status === 304) {
        return { notModified: true, etag: responseEtag };
    }
    const envelope = response.data;
    if (!envelope || envelope.code !== 0 || !envelope.data) {
        throw new ApiError(envelope?.msg || "加载全局配置失败", {
            status: response.status,
            code: envelope?.code,
            reason: envelope?.reason,
        });
    }
    return {
        notModified: false,
        etag: responseEtag || `"${envelope.data.revision}"`,
        data: envelope.data,
    };
}
