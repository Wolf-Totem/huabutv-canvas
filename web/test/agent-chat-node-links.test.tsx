import { test } from "bun:test";
import { runBrowserSuite } from "./run-browser-suite";

test("agent node links render with an isolated React and Markdown environment", () => runBrowserSuite("agent-chat-node-links"), 60000);
