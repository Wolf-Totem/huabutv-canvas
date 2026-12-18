import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("后台全局搜索点击结果跳转，键盘选择与无结果状态正常", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/admin-global-search.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 30000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
}, 35000);

test("全局搜索位于画布TV风格侧栏顶部并支持快捷键打开，不额外占用页面标题区高度", async () => {
    const [shell, css] = await Promise.all([
        Bun.file(new URL("../src/pages/admin/components/admin-shell.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/admin/theme/admin-redesign.css", import.meta.url)).text(),
    ]);

    expect(shell).toContain('className="admin-mmt-menu-button admin-search-trigger"');
    expect(shell).toContain('aria-keyshortcuts="Meta+K Control+K"');
    expect(shell).toContain('<header className="admin-page-header flex shrink-0 flex-col lg:flex-row lg:items-center lg:justify-between">');
    expect(shell).toContain("<AdminGlobalSearch entries={searchEntries} open={searchOpen}");
    expect(css).toContain(".admin-mmt-menu-button.admin-search-trigger");
    expect(css).toContain(".admin-search-shortcut");
});
