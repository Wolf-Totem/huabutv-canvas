import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const workbenchModulePages = {
    imageWorkbench: preloadableLazy(() => import("@/pages/workbench/image-workbench-route")),
    videoWorkbench: preloadableLazy(() => import("@/pages/workbench/video-workbench-page")),
    tasks: preloadableLazy(() => import("@/pages/tasks")),
};

export const workbenchModuleManifests: readonly FeatureModuleManifest[] = [
    {
        id: "image-workbench",
        title: "图片工作台",
        category: "tools",
        routePrefixes: ["/toolbox/image"],
        featureFlag: "imageWorkbenchEnabled",
        legacyAntd: false,
        pages: [workbenchModulePages.imageWorkbench],
        preload: () => {
            void workbenchModulePages.imageWorkbench.preload().catch(() => undefined);
        },
    },
    {
        id: "video-workbench",
        title: "视频工作台",
        category: "tools",
        routePrefixes: ["/toolbox/video"],
        featureFlag: "videoWorkbenchEnabled",
        legacyAntd: false,
        pages: [workbenchModulePages.videoWorkbench],
        preload: () => {
            void workbenchModulePages.videoWorkbench.preload().catch(() => undefined);
        },
    },
    {
        id: "tasks",
        title: "创作历史与任务中心",
        category: "tools",
        routePrefixes: ["/tasks"],
        featureFlag: "taskCenterEnabled",
        legacyAntd: false,
        pages: [workbenchModulePages.tasks],
        preload: () => {
            void workbenchModulePages.tasks.preload().catch(() => undefined);
        },
    },
];
