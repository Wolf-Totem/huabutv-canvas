import type { LazyI18nArea } from "@/i18n";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const CANVAS_I18N_AREAS: readonly LazyI18nArea[] = ["canvasPage", "canvasA", "canvasB", "canvasC"];

export const canvasModulePages = {
    canvas: preloadableLazy(() => import("@/pages/canvas")),
    canvasProject: preloadableLazy(() => import("@/pages/canvas/project")),
};

export const canvasModuleManifest: FeatureModuleManifest = {
    id: "canvas",
    title: "自由画布",
    category: "core",
    routePrefixes: ["/canvas"],
    i18nAreas: CANVAS_I18N_AREAS,
    legacyAntd: true,
    pages: [canvasModulePages.canvas, canvasModulePages.canvasProject],
    preload: (pathname = "") => {
        const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
        // 具体画布项目由 /canvas/:id 自己加载；不要在认证恢复阶段额外预加载画布列表。
        if (segments[0] === "canvas" && segments.length > 1) return;
        void canvasModulePages.canvas.preload().catch(() => undefined);
    },
};
