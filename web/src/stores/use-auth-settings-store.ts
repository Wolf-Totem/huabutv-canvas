import { create } from "zustand";

import { getAuthSettings, type AuthSettings } from "@/services/api/auth";

type AuthSettingsStatus = "idle" | "loading" | "ready" | "error";

type AuthSettingsStore = {
    /** 最近一次成功读取的公开登录配置；刷新失败时保留，避免表单闪空。 */
    settings: AuthSettings | null;
    status: AuthSettingsStatus;
    loadedAt: number;
    /** maxAgeMs 内已读取过则复用；省略时只要读取过就复用。 */
    load: (options?: { maxAgeMs?: number }) => Promise<AuthSettings | null>;
    hydrateFromBootstrap: (value: AuthSettings | null | undefined) => void;
};

let inflight: Promise<AuthSettings | null> | null = null;

/**
 * 公开登录配置（登录方式、注册开关、服务协议、打开方式）。
 * 优先由全局唯一配置中心 GET /api/v1/config/bootstrap 统一注入；
 * 仅在未命中引导快照或显式强刷时按需回源，彻底避免登录弹窗重复请求。
 */
export const useAuthSettingsStore = create<AuthSettingsStore>((set, get) => ({
    settings: null,
    status: "idle",
    loadedAt: 0,
    hydrateFromBootstrap: (value) => {
        if (!value) return;
        set({ settings: value, status: "ready", loadedAt: Date.now() });
    },
    load: ({ maxAgeMs = Number.POSITIVE_INFINITY } = {}) => {
        const { settings, status, loadedAt } = get();
        if (status === "ready" && settings && Date.now() - loadedAt <= maxAgeMs) return Promise.resolve(settings);
        if (inflight) return inflight;
        set({ status: "loading" });
        inflight = import("@/stores/use-global-config-store")
            .then(({ refreshGlobalConfigBootstrap, useGlobalConfigStore }) => refreshGlobalConfigBootstrap().then((boot) => boot?.auth || useGlobalConfigStore.getState().auth))
            .then((bootAuth) => {
                if (bootAuth) {
                    set({ settings: bootAuth, status: "ready", loadedAt: Date.now() });
                    return bootAuth;
                }
                return getAuthSettings().then((value) => {
                    set({ settings: value, status: "ready", loadedAt: Date.now() });
                    return value;
                });
            })
            .catch((error: unknown) => {
                // 只记录失败态，由调用方决定降级方式：登录表单隐藏验证码与第三方入口，注册表单提示重新读取。
                console.warn("读取登录配置失败", error);
                set({ status: "error" });
                return null;
            })
            .finally(() => {
                inflight = null;
            });
        return inflight;
    },
}));

export function hydrateAuthSettingsFromBootstrap(value: AuthSettings | null | undefined) {
    useAuthSettingsStore.getState().hydrateFromBootstrap(value);
}
