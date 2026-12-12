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

// 2. 禁止重新引入 tldraw 依赖
const pkg = JSON.parse(fs.readFileSync(path.join(root, "web/package.json"), "utf8"));
if (pkg.dependencies?.tldraw || pkg.devDependencies?.tldraw) {
    errors.push("web/package.json 禁止重新引入 tldraw（已统一为 Excalidraw 单一白板）");
}

// 3. 新版即梦设计系统与 shadcn 原语必须保持零 !important
const jmCss = fs.readFileSync(path.join(root, "web/src/styles/jimeng-design-system.css"), "utf8");
if (jmCss.includes("!important")) {
    errors.push("web/src/styles/jimeng-design-system.css 禁止出现 !important");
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

if (errors.length > 0) {
    console.error("架构门禁检查未通过：");
    for (const err of errors) console.error("  - " + err);
    process.exit(1);
}
console.log("ALL_ARCH_GUARDS_PASSED=true");
