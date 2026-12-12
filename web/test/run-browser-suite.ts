import { spawnSync } from "node:child_process";
import { resolve } from "node:path";

// Renderers detect browser support on first import. Keep DOM forms and static
// Markdown rendering isolated from other suites installing/removing a window.
export function runBrowserSuite(name: "agent-chat-node-links") {
    const result = spawnSync(process.execPath, ["test", `./test/browser/${name}.browser.tsx`], { cwd: resolve(import.meta.dir, ".."), encoding: "utf8", timeout: 55000 });
    if (result.error) throw result.error;
    if (result.status !== 0) throw new Error(`Browser suite ${name} failed:\n${result.stdout}\n${result.stderr}`);
}
