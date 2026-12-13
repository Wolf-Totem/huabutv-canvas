import { describe, expect, test } from "bun:test";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

import { ensureI18nAreasLoaded, i18n, isI18nAreaLoaded } from "@/i18n";
import "@/lib/workspace-route-modules";
import { featureModuleRegistry, FeatureModuleRegistry, listStoresByLayer, listStoresByOwner, STORE_OWNERSHIP_MANIFEST } from "@/modules";
import { readCoreStyles, readGlobalStyles } from "./helpers/read-styles";

describe("frontend feature module registry & lazy i18n areas", () => {
    test("registers all core workspace modules with unique ids and longest-prefix matching", () => {
        const all = featureModuleRegistry.list();
        expect(all.length).toBeGreaterThanOrEqual(13);

        expect(featureModuleRegistry.matchPath("/")?.id).toBe("create");
        expect(featureModuleRegistry.matchPath("/create")?.id).toBe("create");
        expect(featureModuleRegistry.matchPath("/canvas/proj-123")?.id).toBe("canvas");
        expect(featureModuleRegistry.matchPath("/projects/drama-1")?.id).toBe("drama");
        expect(featureModuleRegistry.matchPath("/ecommerce")?.id).toBe("ecommerce");
        expect(featureModuleRegistry.matchPath("/toolbox/image")?.id).toBe("image-workbench");
        expect(featureModuleRegistry.matchPath("/toolbox/video")?.id).toBe("video-workbench");
        expect(featureModuleRegistry.matchPath("/mcp")?.id).toBe("third-party-mcp");
        expect(featureModuleRegistry.matchPath("/teams/team-1/wallet")?.id).toBe("teams");
        expect(featureModuleRegistry.matchPath("/assets")?.id).toBe("assets");

        const legacyIds = featureModuleRegistry.listLegacyAntdModules().map((m) => m.id);
        expect(legacyIds).not.toContain("create");
        expect(legacyIds).not.toContain("assets");
        expect(legacyIds).not.toContain("third-party-mcp");
        expect(legacyIds).not.toContain("image-workbench");
        expect(legacyIds).not.toContain("video-workbench");
        expect(legacyIds).not.toContain("tasks");
        expect(legacyIds).not.toContain("referral");
        expect(legacyIds).not.toContain("teams");
        expect(legacyIds).not.toContain("plugins");
        expect(legacyIds).toContain("canvas");
    });

    test("declares valid core vs module Zustand store ownership layering", () => {
        expect(listStoresByLayer("core").length).toBeGreaterThanOrEqual(6);
        expect(listStoresByLayer("module").length).toBeGreaterThanOrEqual(8);
        expect(listStoresByOwner("canvas").length).toBeGreaterThanOrEqual(5);
        for (const descriptor of STORE_OWNERSHIP_MANIFEST) {
            const fullPath = resolve(import.meta.dir, "../src", descriptor.path);
            expect(existsSync(fullPath)).toBe(true);
        }
    });

    test("rejects duplicate or empty module registrations", () => {
        const reg = new FeatureModuleRegistry();
        expect(() => reg.register({ id: "", title: "x", category: "core", routePrefixes: ["/x"] })).toThrow();
        reg.register({ id: "demo", title: "Demo", category: "tools", routePrefixes: ["/demo"] });
        expect(() => reg.register({ id: "demo", title: "Dup", category: "tools", routePrefixes: ["/demo"] })).toThrow();
    });

    test("keeps non-home Chinese i18n areas lazy in production source and loads them cleanly", async () => {
        // 静态契约保护：生产入口 src/i18n/index.ts 不得静态导入非首屏中文业务区词典
        const i18nSource = readFileSync(resolve(import.meta.dir, "../src/i18n/index.ts"), "utf8");
        for (const area of ["canvasPage", "canvasA", "canvasB", "canvasC", "drama", "ecommerce"]) {
            expect(i18nSource).not.toMatch(new RegExp(`^import\\s+.*messages/areas/${area}/zh-CN`, "m"));
        }

        // 核心首页词典应立即可用
        expect(i18n.exists("create.home.title", { lng: "zh-CN" }) || i18n.exists("nav.tools.canvas", { lng: "zh-CN" })).toBe(true);

        // 并行触发同一区域的懒加载应去重且正常注入 i18n 命名空间
        await Promise.all([ensureI18nAreasLoaded(["canvasPage", "canvasA", "canvasB", "canvasC"]), ensureI18nAreasLoaded(["canvasPage", "drama", "ecommerce"])]);

        expect(isI18nAreaLoaded("canvasPage")).toBe(true);
        expect(isI18nAreaLoaded("canvasA")).toBe(true);
        expect(isI18nAreaLoaded("canvasB")).toBe(true);
        expect(isI18nAreaLoaded("canvasC")).toBe(true);
        expect(isI18nAreaLoaded("drama")).toBe(true);
        expect(isI18nAreaLoaded("ecommerce")).toBe(true);
        expect(i18n.getResourceBundle("zh-CN", "translation").canvasPage).toBeTruthy();
        expect(i18n.getResourceBundle("zh-CN", "translation").canvasA).toBeTruthy();
    });

    test("keeps globals.css as a thin layer manifest and lazy-loads canvas-workspace.css", () => {
        const manifest = readFileSync(resolve(import.meta.dir, "../src/styles/globals.css"), "utf8");
        expect(manifest.split(/\r?\n/).length).toBeLessThan(30);
        expect(manifest).toContain("./layers/01-tokens-and-base.css");
        expect(manifest).not.toContain("canvas-workspace.css");

        const core = readCoreStyles();
        const all = readGlobalStyles();
        expect(core).not.toContain(".canvas-world-layer {");
        expect(all).toContain(".canvas-world-layer {");
        expect(readFileSync(resolve(import.meta.dir, "../src/pages/canvas/project.tsx"), "utf8")).toContain('import "@/styles/modules/canvas-workspace.css";');
    });
});
