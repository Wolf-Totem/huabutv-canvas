import type { LazyI18nArea } from "@/i18n";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import { featureModuleRegistry } from "@/modules/registry";
import type { FeatureModuleManifest } from "@/modules/types";

const CANVAS_I18N_AREAS: readonly LazyI18nArea[] = ["canvasPage", "canvasA", "canvasB", "canvasC"];
const DRAMA_I18N_AREAS: readonly LazyI18nArea[] = ["drama"];
const ECOMMERCE_I18N_AREAS: readonly LazyI18nArea[] = ["ecommerce"];

// 用户端页面统一在这里声明：路由渲染、模块清单注册与导航意图预取共用同一份组件实例，
// 预取完成后切换页面同步渲染，不再闪出加载提示。
export const workspaceRoutePages = {
    assets: preloadableLazy(() => import("@/pages/assets")),
    canvas: preloadableLazy(() => import("@/pages/canvas")),
    canvasProject: preloadableLazy(() => import("@/pages/canvas/project")),
    create: preloadableLazy(() => import("@/pages/create")),
    ecommerce: preloadableLazy(() => import("@/pages/ecommerce")),
    imageWorkbench: preloadableLazy(() => import("@/pages/workbench/image-workbench-route")),
    videoWorkbench: preloadableLazy(() => import("@/pages/workbench/video-workbench-page")),
    projects: preloadableLazy(() => import("@/pages/projects")),
    projectDetail: preloadableLazy(() => import("@/pages/projects/detail")),
    projectCreate: preloadableLazy(() => import("@/pages/projects/create")),
    skills: preloadableLazy(() => import("@/pages/skills")),
    skillWorkbench: preloadableLazy(() => import("@/pages/skills/skill-workbench-route")),
    plugins: preloadableLazy(() => import("@/pages/plugins")),
    eagleLibrary: preloadableLazy(() => import("@/pages/plugins/eagle")),
    tasks: preloadableLazy(() => import("@/pages/tasks")),
    thirdPartyMcp: preloadableLazy(() => import("@/extensions/third-party-mcp/third-party-mcp-page")),
    settings: preloadableLazy(() => import("@/pages/settings")),
    referral: preloadableLazy(() => import("@/pages/referral")),
};

export const loadCanvasProjectPage = workspaceRoutePages.canvasProject.preload;

function warm(key: keyof typeof workspaceRoutePages) {
    // 预取失败不打断交互；真正打开页面时会重新拉取并交给路由错误页。
    void workspaceRoutePages[key].preload().catch(() => undefined);
}

const workspaceModuleManifests: readonly FeatureModuleManifest[] = [
    {
        id: "create",
        title: "创作首页",
        category: "core",
        routePrefixes: ["/", "/create"],
        legacyAntd: false,
        pages: [workspaceRoutePages.create],
        preload: () => warm("create"),
    },
    {
        id: "canvas",
        title: "自由画布",
        category: "core",
        routePrefixes: ["/canvas"],
        i18nAreas: CANVAS_I18N_AREAS,
        legacyAntd: true,
        pages: [workspaceRoutePages.canvas, workspaceRoutePages.canvasProject],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            // 具体画布项目由 /canvas/:id 自己加载；不要在认证恢复阶段额外预加载画布列表。
            if (segments[0] === "canvas" && segments.length > 1) return;
            warm("canvas");
        },
    },
    {
        id: "assets",
        title: "资产库",
        category: "core",
        routePrefixes: ["/assets"],
        legacyAntd: false,
        pages: [workspaceRoutePages.assets],
        preload: () => warm("assets"),
    },
    {
        id: "drama",
        title: "短剧工作室",
        category: "studio",
        routePrefixes: ["/projects"],
        featureFlag: "shortDramaEnabled",
        i18nAreas: DRAMA_I18N_AREAS,
        legacyAntd: true,
        pages: [workspaceRoutePages.projects, workspaceRoutePages.projectDetail, workspaceRoutePages.projectCreate],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            if (segments[0] === "projects" && segments.length > 1) {
                warm(segments[1] === "new" ? "projectCreate" : "projectDetail");
                return;
            }
            warm("projects");
        },
    },
    {
        id: "ecommerce",
        title: "电商 Agent 工作台",
        category: "studio",
        routePrefixes: ["/ecommerce"],
        i18nAreas: ECOMMERCE_I18N_AREAS,
        legacyAntd: true,
        pages: [workspaceRoutePages.ecommerce],
        preload: () => warm("ecommerce"),
    },
    {
        id: "image-workbench",
        title: "图片工作台",
        category: "tools",
        routePrefixes: ["/toolbox/image"],
        featureFlag: "imageWorkbenchEnabled",
        legacyAntd: false,
        pages: [workspaceRoutePages.imageWorkbench],
        preload: () => warm("imageWorkbench"),
    },
    {
        id: "video-workbench",
        title: "视频工作台",
        category: "tools",
        routePrefixes: ["/toolbox/video"],
        featureFlag: "videoWorkbenchEnabled",
        legacyAntd: false,
        pages: [workspaceRoutePages.videoWorkbench],
        preload: () => warm("videoWorkbench"),
    },
    {
        id: "tasks",
        title: "创作历史与任务中心",
        category: "tools",
        routePrefixes: ["/tasks"],
        featureFlag: "taskCenterEnabled",
        legacyAntd: false,
        pages: [workspaceRoutePages.tasks],
        preload: () => warm("tasks"),
    },
    {
        id: "skills",
        title: "技能中心",
        category: "platform",
        routePrefixes: ["/skills"],
        legacyAntd: true,
        pages: [workspaceRoutePages.skills, workspaceRoutePages.skillWorkbench],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            if (segments[0] === "skills" && segments[2] === "edit") {
                warm("skillWorkbench");
                return;
            }
            warm("skills");
        },
    },
    {
        id: "plugins",
        title: "插件中心",
        category: "platform",
        routePrefixes: ["/plugins"],
        featureFlag: "pluginCenterEnabled",
        legacyAntd: true,
        pages: [workspaceRoutePages.plugins, workspaceRoutePages.eagleLibrary],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            if (segments[0] === "plugins" && segments[1] === "eagle") {
                warm("eagleLibrary");
                return;
            }
            warm("plugins");
        },
    },
    {
        id: "third-party-mcp",
        title: "第三方智能体 MCP",
        category: "platform",
        routePrefixes: ["/mcp"],
        legacyAntd: false,
        pages: [workspaceRoutePages.thirdPartyMcp],
        preload: () => warm("thirdPartyMcp"),
    },
    {
        id: "settings",
        title: "个人设置",
        category: "account",
        routePrefixes: ["/settings"],
        legacyAntd: true,
        pages: [workspaceRoutePages.settings],
        preload: () => warm("settings"),
    },
    {
        id: "referral",
        title: "邀请推广",
        category: "account",
        routePrefixes: ["/referral"],
        legacyAntd: false,
        pages: [workspaceRoutePages.referral],
        preload: () => warm("referral"),
    },
];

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
        warm(segments[1] === "new" ? "projectCreate" : "projectDetail");
        return;
    }
    featureModuleRegistry.preloadByPath(pathnameOrSlug);
}
