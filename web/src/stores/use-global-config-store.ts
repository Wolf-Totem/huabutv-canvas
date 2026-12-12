import { create } from "zustand";

import { fetchGlobalConfigBootstrap, type GlobalConfigBootstrap, type GlobalConfigDefaults } from "@/services/api/global-config";
import type { AuthSettings } from "@/services/api/auth";
import { commitPublicAppearance } from "@/stores/use-appearance-store";
import { hydrateAuthSettingsFromBootstrap } from "@/stores/use-auth-settings-store";
import { defaultFeatureAvailability, useUserStore, type FeatureAvailability, type RuntimeLimits } from "@/stores/use-user-store";
import { DEFAULT_DRAWING_ENGINE, type CanvasDrawingEngineSetting } from "@/lib/canvas/canvas-drawing-engine";

export const DEFAULT_GLOBAL_CONFIG_DEFAULTS: GlobalConfigDefaults = {
    aspectRatios: ["1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"],
    imageResolutions: ["1k", "2k", "4k"],
    videoResolutions: ["480p", "720p", "1080p"],
    pagination: { default: 20, assets: 40, admin: 20 },
};

type GlobalConfigStoreState = {
    hydrated: boolean;
    revision: string;
    etag: string;
    outboundUserAgent: string;
    auth: AuthSettings | null;
    features: FeatureAvailability;
    limits: RuntimeLimits;
    drawingEngine: CanvasDrawingEngineSetting;
    defaults: GlobalConfigDefaults;
    applyBootstrap: (data: GlobalConfigBootstrap, etag: string) => void;
    refresh: (signal?: AbortSignal) => Promise<GlobalConfigBootstrap | null>;
};

let inflightRefresh: Promise<GlobalConfigBootstrap | null> | null = null;

/**
 * 全站前端唯一全局配置源。
 * 一次拉取同步驱动外观品牌、动态 UA、功能开关、登录设置、上传/并发限额、白板引擎与默认选项。
 */
export const useGlobalConfigStore = create<GlobalConfigStoreState>((set, get) => ({
    hydrated: false,
    revision: "",
    etag: "",
    outboundUserAgent: "",
    auth: null,
    features: defaultFeatureAvailability,
    limits: { activeTaskLimit: 5, resourceUploadMB: 50, recycleBinRetentionDays: 30 },
    drawingEngine: { defaultEngine: DEFAULT_DRAWING_ENGINE },
    defaults: DEFAULT_GLOBAL_CONFIG_DEFAULTS,

    applyBootstrap(data, etag) {
        if (data.appearance) {
            commitPublicAppearance(data.appearance);
        }
        if (data.auth) {
            hydrateAuthSettingsFromBootstrap(data.auth);
        }
        const userStore = useUserStore.getState();
        if (data.features) userStore.setFeatures(data.features);
        if (data.limits) userStore.setRuntimeLimits(data.limits);
        if (data.drawingEngine) userStore.setDrawingEngine(data.drawingEngine);

        set({
            hydrated: true,
            revision: data.revision || "",
            etag: etag || (data.revision ? `"${data.revision}"` : ""),
            outboundUserAgent: data.outboundUserAgent || "",
            auth: data.auth || null,
            features: data.features || defaultFeatureAvailability,
            limits: data.limits || get().limits,
            drawingEngine: data.drawingEngine || get().drawingEngine,
            defaults: {
                aspectRatios: data.defaults?.aspectRatios?.length ? data.defaults.aspectRatios : DEFAULT_GLOBAL_CONFIG_DEFAULTS.aspectRatios,
                imageResolutions: data.defaults?.imageResolutions?.length ? data.defaults.imageResolutions : DEFAULT_GLOBAL_CONFIG_DEFAULTS.imageResolutions,
                videoResolutions: data.defaults?.videoResolutions?.length ? data.defaults.videoResolutions : DEFAULT_GLOBAL_CONFIG_DEFAULTS.videoResolutions,
                pagination: data.defaults?.pagination ? { ...DEFAULT_GLOBAL_CONFIG_DEFAULTS.pagination, ...data.defaults.pagination } : DEFAULT_GLOBAL_CONFIG_DEFAULTS.pagination,
            },
        });
    },

    async refresh(signal?: AbortSignal) {
        if (inflightRefresh) return inflightRefresh;
        inflightRefresh = (async () => {
            try {
                const res = await fetchGlobalConfigBootstrap({ etag: get().etag || undefined, signal });
                if (res.notModified) {
                    if (!get().hydrated) set({ hydrated: true });
                    return null;
                }
                get().applyBootstrap(res.data, res.etag);
                return res.data;
            } catch {
                return null;
            } finally {
                inflightRefresh = null;
            }
        })();
        return inflightRefresh;
    },
}));

export function refreshGlobalConfigBootstrap(signal?: AbortSignal) {
    return useGlobalConfigStore.getState().refresh(signal);
}
