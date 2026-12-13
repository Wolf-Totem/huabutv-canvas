#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";

const root = process.cwd();
const errors = [];

// 1. 禁止残留 1.05MB 零引用僵尸 CSS
const zombieCss = [
    "globals-1.css", "globals-2.css", "globals-3.css", "globals-4.css", "globals-5.css", "globals-6.css", "globals-7.css",
    "admin-ui-1.css", "admin-ui-2.css", "admin-ui-3.css", "admin-ui-4.css",
];
for (const file of zombieCss) {
    if (fs.existsSync(path.join(root, "web/src/styles", file))) {
        errors.push(`发现已清理的僵尸样式文件回流：web/src/styles/${file}`);
    }
}

// 2. 禁止重新引入已清退的重复或低效依赖包
const pkg = JSON.parse(fs.readFileSync(path.join(root, "web/package.json"), "utf8"));
const retiredDeps = [
    ["tldraw", "已统一为 Excalidraw 单一白板"],
    ["@ant-design/icons", "已改用轻量内联支付图标与 lucide-react"],
    ["@ant-design/x", "提示词优化面板已改原生语义组件"],
    ["react-aria-components", "Tooltip 已统一收口至 @radix-ui/react-tooltip"],
    ["idb", "本地运行时密钥库已改用原生 IndexedDB 封装"],
];
for (const [dep, reason] of retiredDeps) {
    if (pkg.dependencies?.[dep] || pkg.devDependencies?.[dep]) {
        errors.push(`web/package.json 禁止重新引入 ${dep}（${reason}）`);
    }
}

// 2b. 禁止已清理的零引用死代码文件回流
const retiredDeadFiles = [
    "web/src/components/canvas/canvas-creative-interaction.tsx",
    "web/src/components/canvas/canvas-size-picker.tsx",
    "web/src/components/canvas/previs/previs-prop-library-panel.tsx",
    "web/src/components/image-generation-pending.tsx",
    "web/src/components/ui/aceternity/hover-border-gradient.tsx",
    "web/src/hooks/use-count-up.ts",
];
for (const rel of retiredDeadFiles) {
    if (fs.existsSync(path.join(root, rel))) {
        errors.push(`发现已清理的零引用历史文件回流：${rel}`);
    }
}

// 3. 新版即梦设计系统与后台视觉升级样式必须保持零 !important
const zeroImportantCssFiles = ["web/src/styles/jimeng-design-system.css", "web/src/pages/admin/theme/admin-redesign.css"];
for (const rel of zeroImportantCssFiles) {
    const cssText = fs.readFileSync(path.join(root, rel), "utf8");
    if (cssText.includes("!important")) {
        errors.push(`${rel} 禁止出现 !important`);
    }
}

// 3a. 核心样式层（web/src/styles/layers/）!important 总数只降不升（原 799 处，已压降至 325 以内）
const layerCssDir = path.join(root, "web/src/styles/layers");
let layerImportantCount = 0;
for (const file of fs.readdirSync(layerCssDir)) {
    if (!file.endsWith(".css")) continue;
    const text = fs.readFileSync(path.join(layerCssDir, file), "utf8");
    layerImportantCount += (text.match(/!important/g) || []).length;
}
if (layerImportantCount > 325) {
    errors.push(`web/src/styles/layers/ 的 !important 总数为 ${layerImportantCount}，超过上限 325（禁止新增 !important 覆盖战）`);
}

// 3b. 管理后台壳层不再引入 AntD Dropdown
const adminShellText = fs.readFileSync(path.join(root, "web/src/pages/admin/components/admin-shell.tsx"), "utf8");
if (/\bDropdown\b/.test(adminShellText)) {
    errors.push("web/src/pages/admin/components/admin-shell.tsx 禁止回流 AntD Dropdown");
}

// 4. 验证全局配置中心前后端已接线
const requiredFiles = [
    "backend/internal/app/global_config_bootstrap.go",
    "backend/internal/handler/global_config.go",
    "web/src/services/api/global-config.ts",
    "web/src/stores/use-global-config-store.ts",
    "web/src/components/ui/shadcn/index.ts",
];
for (const rel of requiredFiles) {
    if (!fs.existsSync(path.join(root, rel))) {
        errors.push(`缺少重构核心文件：${rel}`);
    }
}

// 5. 验证 Nginx 已拦截内部桥接路径
const nginxConf = fs.readFileSync(path.join(root, "nginx.conf"), "utf8");
if (!nginxConf.includes("/api/internal/")) {
    errors.push("nginx.conf 缺少 /api/internal/ 公网拦截规则");
}

// 6. 禁止已完成 shadcn/ui 迁移的核心前台模块回流 Ant Design
const antdFreeTargets = [
    "web/src/components/assets/team-asset-share-modal.tsx",
    "web/src/components/auth",
    "web/src/components/ui/base/buttons/delete-button.tsx",
    "web/src/components/ui/base/list-search-input.tsx",
    "web/src/components/ui/shadcn",
    "web/src/components/image-size-picker.tsx",
    "web/src/components/model-picker.tsx",
    "web/src/components/model-logo.tsx",
    "web/src/components/model-icon-picker.tsx",
    "web/src/components/canvas/canvas-delete-projects-dialog.tsx",
    "web/src/components/canvas/canvas-folder-card.tsx",
    "web/src/components/canvas/canvas-history-drawer.tsx",
    "web/src/components/canvas/canvas-project-card.tsx",
    "web/src/components/conversation/voice-recording-button.tsx",
    "web/src/components/layout/app-feedback.tsx",
    "web/src/components/layout/app-providers.tsx",
    "web/src/components/layout/client-root-init.tsx",
    "web/src/components/layout/generation-success-notifier.tsx",
    "web/src/components/layout/language-menu.tsx",
    "web/src/components/layout/page-resource-error-state.tsx",
    "web/src/components/layout/system-announcement-center.tsx",
    "web/src/components/layout/team-invitation-center.tsx",
    "web/src/components/layout/team-space-directory.tsx",
    "web/src/components/layout/workspace-account-card.tsx",
    "web/src/components/layout/workspace-account-menu.tsx",
    "web/src/components/layout/workspace-page.tsx",
    "web/src/components/layout/workspace-sidebar-checkin.tsx",
    "web/src/components/layout/workspace-sidebar-nav.tsx",
    "web/src/components/layout/workspace-state.tsx",
    "web/src/components/layout/workspace-storage-limit-notice.tsx",
    "web/src/components/layout/workspace-wallet-host.tsx",
    "web/src/layouts/user-layout.tsx",
    "web/src/hooks/use-copy-text.ts",
    "web/src/hooks/use-workspace-logout.ts",
    "web/src/extensions/third-party-mcp/third-party-mcp-page.tsx",
    "web/src/pages/auth",
    "web/src/pages/route-error.tsx",
    "web/src/pages/create",
    "web/src/pages/discover/index.tsx",
    "web/src/pages/inspirations/index.tsx",
    "web/src/pages/workbench",
    "web/src/pages/assets",
    "web/src/pages/canvas/index.tsx",
    "web/src/pages/plugins",
];
function collectTsFiles(targetRel) {
    const abs = path.join(root, targetRel);
    if (!fs.existsSync(abs)) return [];
    const stat = fs.statSync(abs);
    if (stat.isFile()) return [abs];
    const results = [];
    for (const entry of fs.readdirSync(abs, { withFileTypes: true })) {
        const next = path.join(targetRel, entry.name);
        if (entry.isDirectory()) results.push(...collectTsFiles(next));
        else if (/\.(ts|tsx)$/.test(entry.name)) results.push(path.join(root, next));
    }
    return results;
}
for (const target of antdFreeTargets) {
    for (const file of collectTsFiles(target)) {
        const content = fs.readFileSync(file, "utf8");
        if (/from\s+["']antd["']/.test(content)) {
            errors.push(`核心前台模块禁止回流 antd：${path.relative(root, file)}`);
        }
    }
}

// 7. 禁止已收口到全局配置中心的前台入口回流零散旧配置请求
const consolidatedConfigGuards = [
    { file: "web/src/layouts/user-layout.tsx", forbidden: /\bgetFeatureAvailability\s*\(/ },
    { file: "web/src/pages/create/index.tsx", forbidden: /\bgetPublicHomeHallConfig\s*\(/ },
    { file: "web/src/components/layout/app-changelog-modal.tsx", forbidden: /\brefreshPublicAppearance\s*\(/ },
    { file: "web/src/pages/assets/index.tsx", forbidden: /\bLegacyAntdScope\b/ },
];
for (const guard of consolidatedConfigGuards) {
    const content = fs.readFileSync(path.join(root, guard.file), "utf8");
    if (guard.forbidden.test(content)) {
        errors.push(`全局配置中心已收口，禁止回流零散旧配置请求：${guard.file}`);
    }
}

// 8. 锁定后端 Go 模块标识为 huabutv/backend，防止旧模块名回流
const goModText = fs.readFileSync(path.join(root, "backend/go.mod"), "utf8");
if (!/^module huabutv\/backend\r?$/m.test(goModText)) {
    errors.push("backend/go.mod 模块路径必须保持为 module huabutv/backend");
}

// 9. 锁定已下沉的后端纯领域包与前端能力判定门禁，防止巨石回流
const extractedDomainFiles = [
    "backend/internal/thinking/config.go",
    "backend/internal/thinking/normalize.go",
    "backend/internal/thinking/apply.go",
    "backend/internal/previspath/path.go",
    "web/src/lib/model-family.ts",
];
for (const rel of extractedDomainFiles) {
    if (!fs.existsSync(path.join(root, rel))) {
        errors.push(`已拆分的独立领域模块缺失：${rel}`);
    }
}
const appThinkingLines = fs.readFileSync(path.join(root, "backend/internal/app/text_thinking.go"), "utf8").split(/\r?\n/).length;
if (appThinkingLines > 210) {
    errors.push(`backend/internal/app/text_thinking.go 应保持薄桥接层（当前 ${appThinkingLines} 行，上限 210 行），新逻辑请写进 internal/thinking`);
}
const videoRegenSource = fs.readFileSync(path.join(root, "web/src/lib/canvas/canvas-video-regeneration.ts"), "utf8");
if (/\bisSeedanceVideoConfig\b/.test(videoRegenSource)) {
    errors.push("canvas-video-regeneration.ts 禁止直接按 Seedance 模型名写死时长限制，请走 model-family 能力声明助手");
}

if (errors.length > 0) {
    console.error("架构门禁检查未通过：");
    for (const err of errors) console.error("  - " + err);
    process.exit(1);
}
console.log("ALL_ARCH_GUARDS_PASSED=true");
