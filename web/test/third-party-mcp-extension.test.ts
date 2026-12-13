import { describe, expect, test } from "bun:test";

import { buildMCPClientConfig, buildMCPQuickTestPrompt, MCP_CAPABILITY_HIGHLIGHTS, MCP_CLIENT_OPTIONS, MCP_FAQ_ITEMS, MCP_PROMPT_TEMPLATES, MCP_TOOL_DIRECTORY, MCP_TUTORIAL_STEPS } from "@/extensions/third-party-mcp/mcp-client-guides";
import { formatMCPAccountCredits, formatMCPAccountGroup, formatMCPTokenPrefix, tokenDailyLimitToCredits } from "@/extensions/third-party-mcp/mcp-portal-api";

describe("third-party-mcp extension guides", () => {
    test("includes mainstream domestic and international AI clients", () => {
        const labels = MCP_CLIENT_OPTIONS.map((item) => item.label);
        for (const required of ["Trae", "WorkBuddy", "Qoder", "Cherry Studio", "Codex", "Claude Code", "Cursor", "Antigravity", "OpenClaw", "MCP JSON"]) {
            expect(labels).toContain(required);
        }
    });

    test("builds valid Bearer and OAuth configs with token injection", () => {
        const bearerTrae = JSON.parse(buildMCPClientConfig("trae", "bearer", "https://mcp.huabu.app/mcp", "hb_mcp_secret123", "画布APP"));
        expect(bearerTrae.mcpServers.huabu.url).toBe("https://mcp.huabu.app/mcp");
        expect(bearerTrae.mcpServers.huabu.headers.Authorization).toBe("Bearer hb_mcp_secret123");

        const bearerWorkbuddy = JSON.parse(buildMCPClientConfig("workbuddy", "bearer", "https://mcp.huabu.app/mcp", "hb_mcp_secret123", "画布APP"));
        expect(bearerWorkbuddy.mcpServers.huabu.transport).toBe("streamable-http");

        const oauthCodex = buildMCPClientConfig("codex", "oauth", "https://mcp.huabu.app/mcp", "", "画布APP");
        expect(oauthCodex).toContain("codex mcp add huabu --url https://mcp.huabu.app/mcp");
        expect(oauthCodex).toContain("画布APP");
        expect(oauthCodex).not.toContain("Bearer");

        const fallbackConfig = JSON.parse(buildMCPClientConfig("trae", "bearer", "", "hb_mcp_secret123", "画布APP"));
        expect(fallbackConfig.mcpServers.huabu.url).not.toContain("huabu.app");
    });

    test("documents all 15 media and short-drama MCP tools plus tutorial steps", () => {
        expect(MCP_TUTORIAL_STEPS).toHaveLength(4);
        expect(MCP_FAQ_ITEMS.length).toBeGreaterThanOrEqual(3);
        const toolNames = MCP_TOOL_DIRECTORY.map((item) => item.name);
        expect(toolNames).toHaveLength(15);
        for (const dramaTool of ["list_dramas", "get_drama_summary", "list_drama_cast", "get_drama_episode", "create_drama_project", "update_drama_shot", "update_drama_segment_prompt", "generate_drama_segments"]) {
            expect(toolNames).toContain(dramaTool);
        }
        expect(buildMCPQuickTestPrompt("画布APP")).toContain("短剧项目");
    });

    test("contains zero legacy brand residue", () => {
        for (const client of MCP_CLIENT_OPTIONS) {
            expect(client.hint).not.toContain("影策");
            expect(client.hint).not.toContain("NovaNova");
            const bearer = buildMCPClientConfig(client.id, "bearer", "https://mcp.huabu.app/mcp", "", "画布APP");
            const oauth = buildMCPClientConfig(client.id, "oauth", "https://mcp.huabu.app/mcp", "", "画布APP");
            expect(bearer).not.toContain("影策");
            expect(oauth).not.toContain("影策");
        }
        for (const item of MCP_CAPABILITY_HIGHLIGHTS) {
            expect(item.title + item.description).not.toContain("影策");
        }
        for (const tpl of MCP_PROMPT_TEMPLATES) {
            const prompt = tpl.buildPrompt("画布APP");
            expect(prompt).toContain("三方智能体mcp");
            expect(prompt).not.toContain("影策");
            expect(prompt).not.toContain("NovaNova");
        }
        for (const step of MCP_TUTORIAL_STEPS) {
            expect(step.title + step.summary + (step.tip || "")).not.toContain("影策");
        }
        for (const tool of MCP_TOOL_DIRECTORY) {
            expect(tool.label + tool.description).not.toContain("影策");
        }
        for (const faq of MCP_FAQ_ITEMS) {
            expect(faq.question + faq.answer).not.toContain("影策");
        }
    });

    test("formats backend account credits, user group, token prefix and edit defaults accurately", () => {
        expect(
            formatMCPAccountCredits({
                userId: "u1",
                username: "xiaolang",
                displayName: "小狼",
                userGroup: "default",
                availableMicrocredits: 121_690_160,
                reservedMicrocredits: 0,
                availableCredits: "121.69016",
                reservedCredits: "0",
            }),
        ).toBe("121.69016 积分");

        expect(
            formatMCPAccountCredits({
                userId: "u2",
                username: "fallback",
                displayName: "兜底",
                userGroup: "vip",
                availableMicrocredits: 25_500_000,
                reservedMicrocredits: 0,
                availableCredits: "",
                reservedCredits: "0",
            }),
        ).toBe("25.5 积分");

        expect(
            formatMCPAccountGroup({
                userId: "u1",
                username: "xiaolang",
                displayName: "小狼",
                userGroup: "default",
                availableMicrocredits: 0,
                reservedMicrocredits: 0,
                availableCredits: "0",
                reservedCredits: "0",
            }),
        ).toBe("默认分组");

        expect(
            formatMCPAccountGroup({
                userId: "u2",
                username: "vip",
                displayName: "VIP",
                userGroup: "VIP 会员",
                availableMicrocredits: 0,
                reservedMicrocredits: 0,
                availableCredits: "0",
                reservedCredits: "0",
            }),
        ).toBe("VIP 会员");

        expect(formatMCPTokenPrefix("hb_mcp_h_Xc90q2u...")).toBe("hb_mcp_h_Xc90q2u...");
        expect(formatMCPTokenPrefix("hb_mcp_abc123")).toBe("hb_mcp_abc123…");
        expect(tokenDailyLimitToCredits({ dailyLimitMicrocredits: 200_000_000 })).toBe(200);
        expect(tokenDailyLimitToCredits({ dailyLimitMicrocredits: 0 })).toBe(0);
    });
});
