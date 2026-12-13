/**
 * 前端状态库（Zustand Store）分层归属清单。
 *
 * 将全站 Store 明确划分为两层：
 * - core：应用底座级共享状态（认证、全局配置、主题、语言、弹窗、模型目录、外观等）；
 * - module：归属特定业务域的局部状态（画布、创作偏好、资产库、插件、智能体、3D 预演等），
 *   禁止底座层反向依赖 module 层状态。
 */
export type StoreLayer = "core" | "module";

export interface StoreOwnershipDescriptor {
    id: string;
    path: string;
    layer: StoreLayer;
    owner: string;
}

export const STORE_OWNERSHIP_MANIFEST: readonly StoreOwnershipDescriptor[] = [
    // ---- Core 底座层 ----
    { id: "user", path: "stores/use-user-store.ts", layer: "core", owner: "core" },
    { id: "global-config", path: "stores/use-global-config-store.ts", layer: "core", owner: "core" },
    { id: "config", path: "stores/use-config-store.ts", layer: "core", owner: "core" },
    { id: "model-catalog", path: "stores/use-model-catalog-store.ts", layer: "core", owner: "core" },
    { id: "auth-dialog", path: "stores/use-auth-dialog-store.ts", layer: "core", owner: "core" },
    { id: "auth-settings", path: "stores/use-auth-settings-store.ts", layer: "core", owner: "core" },
    { id: "theme", path: "stores/use-theme-store.ts", layer: "core", owner: "core" },
    { id: "locale", path: "stores/use-locale-store.ts", layer: "core", owner: "core" },
    { id: "appearance", path: "stores/use-appearance-store.ts", layer: "core", owner: "core" },
    { id: "appearance-preferences", path: "stores/use-appearance-preferences-store.ts", layer: "core", owner: "core" },
    { id: "document-title", path: "stores/use-document-title-store.ts", layer: "core", owner: "core" },
    { id: "notification-preferences", path: "stores/use-notification-preferences-store.ts", layer: "core", owner: "core" },
    { id: "local-runtime", path: "stores/use-local-runtime-store.ts", layer: "core", owner: "core" },
    { id: "sync-progress", path: "stores/use-sync-progress-store.ts", layer: "core", owner: "core" },

    // ---- Module 业务域层 ----
    { id: "creation-preferences", path: "stores/use-creation-preferences-store.ts", layer: "module", owner: "create" },
    { id: "inspiration", path: "stores/use-inspiration-store.ts", layer: "module", owner: "create" },
    { id: "asset", path: "stores/use-asset-store.ts", layer: "module", owner: "assets" },
    { id: "plugin", path: "stores/use-plugin-store.ts", layer: "module", owner: "plugins" },
    { id: "global-agent", path: "stores/use-global-agent-store.ts", layer: "module", owner: "agent" },
    { id: "canvas", path: "stores/canvas/use-canvas-store.ts", layer: "module", owner: "canvas" },
    { id: "canvas-history", path: "stores/canvas/use-canvas-history-store.ts", layer: "module", owner: "canvas" },
    { id: "canvas-prompt-preferences", path: "stores/canvas/use-canvas-prompt-preferences-store.ts", layer: "module", owner: "canvas" },
    { id: "canvas-theme", path: "stores/canvas/use-canvas-theme-store.ts", layer: "module", owner: "canvas" },
    { id: "canvas-ui", path: "stores/canvas/use-canvas-ui-store.ts", layer: "module", owner: "canvas" },
    { id: "previs-workbench", path: "stores/canvas/use-previs-workbench-store.ts", layer: "module", owner: "canvas" },
];

export function listStoresByLayer(layer: StoreLayer): StoreOwnershipDescriptor[] {
    return STORE_OWNERSHIP_MANIFEST.filter((item) => item.layer === layer);
}

export function listStoresByOwner(owner: string): StoreOwnershipDescriptor[] {
    return STORE_OWNERSHIP_MANIFEST.filter((item) => item.owner === owner);
}
