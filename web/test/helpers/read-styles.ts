import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

const stylesRoot = resolve(import.meta.dir, "../../src/styles");

function expandLocalImports(filePath: string, visited = new Set<string>()): string {
    const abs = resolve(filePath);
    if (visited.has(abs)) return "";
    visited.add(abs);
    const content = readFileSync(abs, "utf8").replace(/\r\n/g, "\n");
    return content.replace(/^@import\s+["'](\.[^"']+)["'];\s*$/gm, (_, rel: string) => {
        const target = resolve(dirname(abs), rel);
        return expandLocalImports(target, visited);
    });
}

/**
 * 读取全局基础样式入口（globals.css 及其直接 @import 的全部 core layers，不含懒加载业务模块样式）。
 */
export function readCoreStyles(): string {
    return expandLocalImports(resolve(stylesRoot, "globals.css"));
}

/**
 * 读取全量工作台样式（core layers + 按需加载的模块样式，如 modules/canvas-workspace.css），
 * 让样式回归测试不再死耦合于单一巨型 globals.css 文件。
 */
export function readGlobalStyles(): string {
    const core = readCoreStyles();
    const canvasModule = expandLocalImports(resolve(stylesRoot, "modules/canvas-workspace.css"));
    return `${core}\n${canvasModule}`;
}
