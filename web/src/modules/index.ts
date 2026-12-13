import { assetsModuleManifest, assetsModulePages } from "./assets/manifest";
import { canvasModuleManifest, canvasModulePages } from "./canvas/manifest";
import { createModuleManifest, createModulePages } from "./create/manifest";
import { dramaModuleManifest, dramaModulePages } from "./drama/manifest";
import { ecommerceModuleManifest, ecommerceModulePages } from "./ecommerce/manifest";
import { platformModuleManifests, platformModulePages } from "./platform/manifest";
import { featureModuleRegistry } from "./registry";
import type { FeatureModuleManifest } from "./types";
import { workbenchModuleManifests, workbenchModulePages } from "./workbench/manifest";

export { canvasNodeRegistry, CanvasNodeRegistry, type CanvasNodeCategory, type CanvasNodeDescriptor, type CanvasNodeLayoutLane } from "./canvas/node-registry";
export { featureModuleRegistry, FeatureModuleRegistry } from "./registry";
export { listStoresByLayer, listStoresByOwner, STORE_OWNERSHIP_MANIFEST, type StoreLayer, type StoreOwnershipDescriptor } from "./store-layers";
export type { FeatureModuleManifest, ModuleCategory } from "./types";

// 聚合各独立业务模块声明的懒加载路由页，保持全站单一模块入口。
export const workspaceRoutePages = {
    ...assetsModulePages,
    ...canvasModulePages,
    ...createModulePages,
    ...dramaModulePages,
    ...ecommerceModulePages,
    ...workbenchModulePages,
    ...platformModulePages,
};

export const loadCanvasProjectPage = workspaceRoutePages.canvasProject.preload;

export const workspaceModuleManifests: readonly FeatureModuleManifest[] = [createModuleManifest, canvasModuleManifest, assetsModuleManifest, dramaModuleManifest, ecommerceModuleManifest, ...workbenchModuleManifests, ...platformModuleManifests];

// 启动时一次性注册全部前台功能模块清单，并自动把按需中文词典挂接到对应模块页面。
for (const manifest of workspaceModuleManifests) {
    if (!featureModuleRegistry.get(manifest.id)) {
        featureModuleRegistry.register(manifest);
    }
}

export function preloadWorkspaceRoute(pathnameOrSlug: string) {
    const segments = pathnameOrSlug.split(/[?#]/, 1)[0].split("/").filter(Boolean);
    const slug = segments[0] || "create";
    // 具体画布项目由 /canvas/:id 自己加载；不要在认证恢复阶段额外预加载画布列表。
    if (slug === "canvas" && segments.length > 1) return;
    if (slug === "projects" && segments.length > 1) {
        const target = segments[1] === "new" ? workspaceRoutePages.projectCreate : workspaceRoutePages.projectDetail;
        void target.preload().catch(() => undefined);
        return;
    }
    featureModuleRegistry.preloadByPath(pathnameOrSlug);
}
