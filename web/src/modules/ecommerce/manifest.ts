import type { LazyI18nArea } from "@/i18n";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const ECOMMERCE_I18N_AREAS: readonly LazyI18nArea[] = ["ecommerce"];

export const ecommerceModulePages = {
    ecommerce: preloadableLazy(() => import("@/pages/ecommerce")),
};

export const ecommerceModuleManifest: FeatureModuleManifest = {
    id: "ecommerce",
    title: "电商 Agent 工作台",
    category: "studio",
    routePrefixes: ["/ecommerce"],
    i18nAreas: ECOMMERCE_I18N_AREAS,
    legacyAntd: true,
    pages: [ecommerceModulePages.ecommerce],
    preload: () => {
        void ecommerceModulePages.ecommerce.preload().catch(() => undefined);
    },
};
