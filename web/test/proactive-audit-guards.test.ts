import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const webSrc = (rel: string) => readFileSync(resolve(import.meta.dir, "../src", rel), "utf8");

describe("全站主动巡检与暗黑模式防退化守卫", () => {
    test("首页语音输入与更新日志弹窗不再引入 AntD，避免在纯 shadcn 路由下出现亮色白底泄漏", () => {
        expect(webSrc("components/conversation/voice-recording-inline.tsx")).not.toMatch(/from\s+["']antd["']/);
        expect(webSrc("components/layout/app-changelog-dialog.tsx")).not.toMatch(/from\s+["']antd["']/);
        expect(webSrc("components/layout/app-changelog-dialog.tsx")).not.toContain("AppModal");
        expect(webSrc("components/layout/app-changelog-dialog.tsx")).toContain("ShadcnDialog");
    });

    test("画布多维表格生成不再使用静态 antd message，改由调用方注入主题感知通知器", () => {
        const src = webSrc("pages/canvas/list-mode-generator.ts");
        expect(src).not.toMatch(/from\s+["']antd["']/);
        expect(src).toContain("notify = noopNotifier");
    });

    test("后台统一 Switch 控件不再传入已废弃的 size='default'", () => {
        const src = webSrc("pages/admin/ui/controls.tsx");
        expect(src).not.toContain('size={size === "sm" ? "small" : "default"}');
        expect(src).toContain('size={size === "sm" ? "small" : "medium"}');
    });

    test("后台导航已移除无用的系统更新入口，旧路由自动重定向到资源与策略", () => {
        expect(webSrc("pages/admin/components/admin-shell.tsx")).not.toContain("/admin/settings/system-update");
        expect(webSrc("router.tsx")).toContain('{ path: "settings/system-update", element: <Navigate to="/admin/settings/runtime-policy" replace /> }');
    });

    test("分页组件与管理列表对缺失数字或空数组具备空值保护", () => {
        expect(webSrc("components/layout/workspace-page.tsx")).toContain("const safeTotal = Number.isFinite(total)");
        expect(webSrc("pages/admin/referral/referral-admin-page.tsx")).toContain(".setting ?? null");
    });

    test("管理后台防火墙封死全部前台暗黑变量与弹窗皮肤，杜绝黑底黑字串色", () => {
        const tokens = webSrc("pages/admin/theme/admin-tokens.css");
        const chrome = webSrc("pages/admin/theme/admin-chrome.css");
        const pagination = webSrc("components/layout/workspace-page.tsx");

        for (const requiredToken of [
            "--hb-modal-bg: #ffffff;",
            "--jm-surface-elevated: var(--admin-surface);",
            "--user-ink: var(--admin-text);",
            "--library-surface: var(--admin-surface-2);",
            "--bg-tertiary: var(--admin-surface-2);",
            "--workspace-surface-strong: var(--admin-surface);",
            "--text-secondary: var(--admin-text-secondary);",
            "--unified-input-surface: var(--admin-surface);",
        ]) {
            expect(tokens).toContain(requiredToken);
        }

        expect(chrome).toContain("body.admin-overlays .ant-modal-root .ant-modal-content");
        expect(chrome).toContain("[data-admin-root] .app-segmented");
        expect(pagination).not.toContain("bg-[#151518] text-[#f5f5f7]");
    });
});
