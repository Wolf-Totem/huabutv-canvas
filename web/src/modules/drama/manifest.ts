import type { LazyI18nArea } from "@/i18n";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const DRAMA_I18N_AREAS: readonly LazyI18nArea[] = ["drama"];

export const dramaModulePages = {
    projects: preloadableLazy(() => import("@/pages/projects")),
    projectDetail: preloadableLazy(() => import("@/pages/projects/detail")),
    projectCreate: preloadableLazy(() => import("@/pages/projects/create")),
};

export const dramaModuleManifest: FeatureModuleManifest = {
    id: "drama",
    title: "短剧工作室",
    category: "studio",
    routePrefixes: ["/projects"],
    featureFlag: "shortDramaEnabled",
    i18nAreas: DRAMA_I18N_AREAS,
    legacyAntd: true,
    pages: [dramaModulePages.projects, dramaModulePages.projectDetail, dramaModulePages.projectCreate],
    preload: (pathname = "") => {
        const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
        if (segments[0] === "projects" && segments.length > 1) {
            const target = segments[1] === "new" ? dramaModulePages.projectCreate : dramaModulePages.projectDetail;
            void target.preload().catch(() => undefined);
            return;
        }
        void dramaModulePages.projects.preload().catch(() => undefined);
    },
};
