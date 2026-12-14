import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { applyModalStyle, DEFAULT_MODAL_STYLE, MODAL_STYLE_OPTIONS, modalStyleOption, normalizeModalStyle } from "../src/lib/modal-styles";
import { normalizePublicAppearance } from "../src/stores/use-appearance-store";

const webRoot = resolve(import.meta.dir, "..");

function readWebFile(relativePath: string) {
    return readFileSync(resolve(webRoot, relativePath), "utf8");
}

describe("全站统一弹窗风格系统（4 套可选，默认方案 D · nebula）", () => {
    test("默认风格为方案 D（nebula），且提供全部 4 套可选风格", () => {
        expect(DEFAULT_MODAL_STYLE).toBe("nebula");
        expect(MODAL_STYLE_OPTIONS.map((item) => item.id)).toEqual(["nebula", "frost", "obsidian", "velvet"]);
        expect(MODAL_STYLE_OPTIONS.map((item) => item.code)).toEqual(["D", "A", "B", "C"]);
        expect(modalStyleOption("nebula").recommended).toBe(true);
        for (const item of MODAL_STYLE_OPTIONS) {
            expect(item.name.trim().length).toBeGreaterThan(0);
            expect(item.tagline.trim().length).toBeGreaterThan(0);
            expect(item.description.trim().length).toBeGreaterThan(0);
        }
    });

    test("normalizeModalStyle 与外观归一化能规范化有效值并兜底回退到 nebula", () => {
        expect(normalizeModalStyle("nebula")).toBe("nebula");
        expect(normalizeModalStyle("FROST")).toBe("frost");
        expect(normalizeModalStyle("  obsidian ")).toBe("obsidian");
        expect(normalizeModalStyle("velvet")).toBe("velvet");
        expect(normalizeModalStyle("")).toBe("nebula");
        expect(normalizeModalStyle(undefined)).toBe("nebula");
        expect(normalizeModalStyle(null)).toBe("nebula");
        expect(normalizeModalStyle("unknown-style")).toBe("nebula");

        expect(normalizePublicAppearance({ modalStyle: "velvet" }).modalStyle).toBe("velvet");
        expect(normalizePublicAppearance({}).modalStyle).toBe("nebula");
    });

    test("applyModalStyle 能同步写入根节点 data-modal-style", () => {
        const target = {
            documentElement: {
                dataset: {} as Record<string, string>,
            },
        } as unknown as Document;

        expect(applyModalStyle("obsidian", target, false)).toBe("obsidian");
        expect(target.documentElement.dataset.modalStyle).toBe("obsidian");

        expect(applyModalStyle("invalid", target, false)).toBe("nebula");
        expect(target.documentElement.dataset.modalStyle).toBe("nebula");
    });

    test("全站弹窗壳层、样式表与后台配置接线保持一致且无冲突", () => {
        const applicationSource = readWebFile("src/application.tsx");
        expect(applicationSource).toContain('import "./styles/shared/modal-theme.css";');

        const dialogSource = readWebFile("src/components/ui/shadcn/dialog.tsx");
        expect(dialogSource).toContain("hb-modal-overlay");
        expect(dialogSource).toContain("hb-modal-shell");
        expect(dialogSource).toContain("hb-modal-close");
        expect(dialogSource).toContain("max-w-[540px]");
        expect(dialogSource).not.toContain("w-[min(92vw,540px)]");

        const themeCss = readWebFile("src/styles/shared/modal-theme.css");
        for (const id of ["nebula", "frost", "obsidian", "velvet"]) {
            expect(themeCss).toContain(`data-modal-style="${id}"`);
        }
        // 严禁在弹窗关键帧里再次写 translate(-50%, -50%)，避免与 Tailwind v4 的独立 translate: -50% -50% 叠加导致弹窗偏到屏幕左上角
        expect(themeCss).not.toContain("transform: translate(-50%");
        expect(themeCss).toContain(".hb-modal-shell.library-drawer");
        expect(themeCss).toContain(":not(.workspace-wallet-fullscreen)");
        expect(themeCss).toContain(":not(.canvas-image-preview-modal)");
        expect(themeCss).toContain(":not(.is-fullscreen)");

        const jimengCss = readWebFile("src/styles/jimeng-design-system.css");
        expect(jimengCss).not.toContain("html .app-user-workspace :is(.wb-shell, .wb-library-modal");

        const adminUiCss = readWebFile("src/styles/admin-ui.css");
        expect(adminUiCss).toContain("border: var(--hb-modal-border");
        expect(adminUiCss).toContain("border-radius: var(--hb-modal-radius");
        expect(adminUiCss).toContain("background: var(--hb-modal-bg");

        const adminChromeCss = readWebFile("src/pages/admin/theme/admin-chrome.css");
        expect(adminChromeCss).toContain("var(--hb-modal-bg");

        const appearancePageSource = readWebFile("src/pages/admin/settings/appearance-settings-page.tsx");
        expect(appearancePageSource).toContain("ModalStyleSelector");
        expect(appearancePageSource).toContain('title="全局弹窗风格"');
        expect(appearancePageSource).toContain('title="皮肤主题"');
    });
});
