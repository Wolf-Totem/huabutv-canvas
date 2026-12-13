import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const assetsModulePages = {
    assets: preloadableLazy(() => import("@/pages/assets")),
};

export const assetsModuleManifest: FeatureModuleManifest = {
    id: "assets",
    title: "资产库",
    category: "core",
    routePrefixes: ["/assets"],
    legacyAntd: false,
    pages: [assetsModulePages.assets],
    preload: () => {
        void assetsModulePages.assets.preload().catch(() => undefined);
    },
};
