import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const createModulePages = {
    create: preloadableLazy(() => import("@/pages/create")),
};

export const createModuleManifest: FeatureModuleManifest = {
    id: "create",
    title: "创作首页",
    category: "core",
    routePrefixes: ["/", "/create"],
    legacyAntd: false,
    pages: [createModulePages.create],
    preload: () => {
        void createModulePages.create.preload().catch(() => undefined);
    },
};
