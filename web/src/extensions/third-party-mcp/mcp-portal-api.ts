import { http } from "@/services/api/request";

export type MCPAccountInfo = {
    userId: string;
    username: string;
    displayName: string;
    email?: string;
    role?: string;
    userGroup: string;
    availableMicrocredits: number;
    reservedMicrocredits: number;
    availableCredits: string;
    reservedCredits: string;
    brandName?: string;
};

export type MCPTokenRecord = {
    id: string;
    name: string;
    kind: "api_key" | "oauth" | string;
    clientName?: string;
    tokenPrefix: string;
    dailyLimitMicrocredits: number;
    dailyLimitCredits: string;
    todaySpentMicrocredits: number;
    todaySpentCredits: string;
    rpmLimit: number;
    createdAt: string;
    lastUsedAt?: string;
    expiresAt?: string;
    revokedAt?: string;
};

export type MCPUsageRecord = {
    id: string;
    tokenId?: string;
    userId?: string;
    toolName: string;
    model?: string;
    taskId?: string;
    chargeMicrocredits?: number;
    chargeCredits: string;
    status: string;
    errorText?: string;
    createdAt: string;
};

export type MCPPortalOverview = {
    authenticated: boolean;
    brandName: string;
    mcpUrl: string;
    mainSiteUrl: string;
    account?: MCPAccountInfo;
    todaySpentCredits: string;
    defaultDailyCredits: number;
    defaultRequestsPerMin: number;
    tokens: MCPTokenRecord[];
    usage: MCPUsageRecord[];
};

export type MCPTokenCreatePayload = {
    name: string;
    dailyCredits: number;
    rpmLimit: number;
};

export type MCPTokenUpdatePayload = {
    name: string;
    dailyCredits: number;
    rpmLimit: number;
};

export type MCPTokenCreateResult = {
    token: string;
    record: MCPTokenRecord;
};

export type MCPTokenUpdateResult = {
    updated: boolean;
    record: MCPTokenRecord;
};

export function formatMCPAccountCredits(account?: MCPAccountInfo): string {
    if (!account) return "";
    const direct = typeof account.availableCredits === "string" ? account.availableCredits.trim() : "";
    if (direct) return `${direct} 积分`;
    if (typeof account.availableMicrocredits === "number" && Number.isFinite(account.availableMicrocredits)) {
        const value = account.availableMicrocredits / 1_000_000;
        const formatted = Number.isInteger(value) ? String(value) : value.toFixed(6).replace(/\.?0+$/, "");
        return `${formatted} 积分`;
    }
    return "";
}

export function formatMCPAccountGroup(account?: MCPAccountInfo): string {
    const raw = account?.userGroup?.trim() || "";
    if (!raw || raw.toLowerCase() === "default") return "默认分组";
    return raw;
}

export function formatMCPTokenPrefix(prefix: string): string {
    const trimmed = prefix.trim();
    if (!trimmed) return "—";
    if (trimmed.endsWith("...") || trimmed.endsWith("…")) return trimmed;
    return `${trimmed}…`;
}

export function tokenDailyLimitToCredits(token: Pick<MCPTokenRecord, "dailyLimitMicrocredits">): number {
    if (!Number.isFinite(token.dailyLimitMicrocredits) || token.dailyLimitMicrocredits <= 0) return 0;
    return Math.round(token.dailyLimitMicrocredits / 1_000_000);
}

export function getMCPPortalOverview(signal?: AbortSignal) {
    return http.get<MCPPortalOverview>("/mcp-portal/me", { signal });
}

export function createMCPPortalToken(payload: MCPTokenCreatePayload) {
    return http.post<MCPTokenCreateResult>("/mcp-portal/tokens", payload);
}

export function updateMCPPortalToken(tokenId: string, payload: MCPTokenUpdatePayload) {
    return http.patch<MCPTokenUpdateResult>(`/mcp-portal/tokens/${encodeURIComponent(tokenId)}`, payload);
}

export function revokeMCPPortalToken(tokenId: string) {
    return http.delete<{ revoked: boolean }>(`/mcp-portal/tokens/${encodeURIComponent(tokenId)}`);
}
