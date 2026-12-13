import type { AgentRequestTarget } from "@/lib/agent-page-context";
import { dramaKeys } from "@/lib/drama/drama-query-keys";
import { appQueryClient } from "@/lib/query-client";
import type { AgentRun } from "@/services/api/agent";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";
import type { ApprovalState } from "./canvas-cloud-agent-events";

export const AGENT_PAGE_NAVIGATION_TOOLS = new Set(["workspace_open", "workspace_canvas_create", "drama_open_view", "drama_project_create"]);
export const AGENT_PAGE_READING_TOOLS = new Set(["workspace_read", "admin_channel_read", "drama_model_list", "drama_studio_read", "drama_shot_read", "drama_chapter_read"]);
export const AGENT_PAGE_CONTROL_TOOLS = new Set(["workspace_page_control", "workspace_form_action", "admin_channel_update", "drama_settings_update", "drama_shot_update", "drama_episode_create", "drama_chapter_update"]);
export const DRAMA_MUTATION_TOOLS = new Set(["drama_settings_update", "drama_shot_update", "drama_episode_create", "drama_chapter_update", "drama_adopt_canvas_media"]);

const PAGE_ACTIVITY_MIN_DURATION = 280;
const PAGE_NAVIGATION_TIMEOUT = 3000;
const PAGE_NAVIGATION_POLL_INTERVAL = 50;

export function currentAgentTarget(): AgentRequestTarget {
    const { canvas, page } = useGlobalAgentStore.getState();
    return canvas ? { canvasId: canvas.canvasId } : { canvasId: "", ...(page ? { pageContext: { ...page.context } } : {}) };
}

export function agentPageActivityDescriptor(tool: string) {
    if (tool === "drama_project_create") return { kind: "navigation" as const, label: "创建短剧" };
    if (AGENT_PAGE_NAVIGATION_TOOLS.has(tool)) return { kind: "navigation" as const, label: "打开页面" };
    if (AGENT_PAGE_READING_TOOLS.has(tool)) return { kind: "reading" as const, label: "读取页面" };
    if (AGENT_PAGE_CONTROL_TOOLS.has(tool)) return { kind: "control" as const, label: "处理页面" };
    return null;
}

export function finishPageActivityAfterVisible(id: string, status: "success" | "failed") {
    window.setTimeout(() => useGlobalAgentStore.getState().finishPageActivity(id, status), PAGE_ACTIVITY_MIN_DURATION);
}

export function waitForPageNavigation(route: string, onReached: () => void, onTimeout: () => void) {
    const deadline = Date.now() + PAGE_NAVIGATION_TIMEOUT;
    const currentRoute = () => `${window.location.pathname}${window.location.search}${window.location.hash}`;
    const check = () => {
        if (currentRoute() === route) {
            onReached();
            return;
        }
        if (Date.now() >= deadline) {
            onTimeout();
            return;
        }
        window.setTimeout(check, PAGE_NAVIGATION_POLL_INTERVAL);
    };
    check();
}

export function invalidateDramaQueriesAfterAgentMutation(projectId: string, episodeId?: string) {
    void appQueryClient.invalidateQueries({ queryKey: dramaKeys.summary(projectId), exact: true });
    void appQueryClient.invalidateQueries({ queryKey: dramaKeys.episodes(projectId) });
    void appQueryClient.invalidateQueries({ queryKey: dramaKeys.chapters(projectId) });
    void appQueryClient.invalidateQueries({ queryKey: ["drama", projectId, "chapter"] });
    void appQueryClient.invalidateQueries({ queryKey: dramaKeys.jobs(projectId) });
    void appQueryClient.invalidateQueries({ queryKey: ["drama", projectId, "takes"] });
    void appQueryClient.invalidateQueries({ queryKey: dramaKeys.cast(projectId) });
    if (episodeId) void appQueryClient.invalidateQueries({ queryKey: dramaKeys.episode(projectId, episodeId) });
}

export function approvalStateFromRun(nextRun: AgentRun | null): ApprovalState | null {
    const approval = nextRun?.approval;
    if (!approval?.approvalId || approval.decision) return null;
    return { approvalId: approval.approvalId, detail: approval, reason: approval.reason || "" };
}
