import { preloadableLazy } from "@/lib/preloadable-lazy";
import type { FeatureModuleManifest } from "@/modules/types";

export const platformModulePages = {
    skills: preloadableLazy(() => import("@/pages/skills")),
    skillWorkbench: preloadableLazy(() => import("@/pages/skills/skill-workbench-route")),
    plugins: preloadableLazy(() => import("@/pages/plugins")),
    eagleLibrary: preloadableLazy(() => import("@/pages/plugins/eagle")),
    thirdPartyMcp: preloadableLazy(() => import("@/extensions/third-party-mcp/third-party-mcp-page")),
    settings: preloadableLazy(() => import("@/pages/settings")),
    referral: preloadableLazy(() => import("@/pages/referral")),
    teams: preloadableLazy(() => import("@/pages/teams")),
};

export const platformModuleManifests: readonly FeatureModuleManifest[] = [
    {
        id: "skills",
        title: "技能中心",
        category: "platform",
        routePrefixes: ["/skills"],
        legacyAntd: true,
        pages: [platformModulePages.skills, platformModulePages.skillWorkbench],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            if (segments[0] === "skills" && segments[2] === "edit") {
                void platformModulePages.skillWorkbench.preload().catch(() => undefined);
                return;
            }
            void platformModulePages.skills.preload().catch(() => undefined);
        },
    },
    {
        id: "plugins",
        title: "插件中心",
        category: "platform",
        routePrefixes: ["/plugins"],
        featureFlag: "pluginCenterEnabled",
        legacyAntd: false,
        pages: [platformModulePages.plugins, platformModulePages.eagleLibrary],
        preload: (pathname = "") => {
            const segments = pathname.split(/[?#]/, 1)[0].split("/").filter(Boolean);
            if (segments[0] === "plugins" && segments[1] === "eagle") {
                void platformModulePages.eagleLibrary.preload().catch(() => undefined);
                return;
            }
            void platformModulePages.plugins.preload().catch(() => undefined);
        },
    },
    {
        id: "third-party-mcp",
        title: "第三方智能体 MCP",
        category: "platform",
        routePrefixes: ["/mcp"],
        legacyAntd: false,
        pages: [platformModulePages.thirdPartyMcp],
        preload: () => {
            void platformModulePages.thirdPartyMcp.preload().catch(() => undefined);
        },
    },
    {
        id: "teams",
        title: "公司与团队",
        category: "platform",
        routePrefixes: ["/teams"],
        featureFlag: "teamsEnabled",
        legacyAntd: false,
        pages: [platformModulePages.teams],
        preload: () => {
            void platformModulePages.teams.preload().catch(() => undefined);
        },
    },
    {
        id: "settings",
        title: "个人设置",
        category: "account",
        routePrefixes: ["/settings"],
        legacyAntd: true,
        pages: [platformModulePages.settings],
        preload: () => {
            void platformModulePages.settings.preload().catch(() => undefined);
        },
    },
    {
        id: "referral",
        title: "邀请推广",
        category: "account",
        routePrefixes: ["/referral"],
        legacyAntd: false,
        pages: [platformModulePages.referral],
        preload: () => {
            void platformModulePages.referral.preload().catch(() => undefined);
        },
    },
];
