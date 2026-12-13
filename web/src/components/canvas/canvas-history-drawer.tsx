import { useMemo, useState } from "react";
import { Clock, Clock3, ExternalLink, History, Trash2, X } from "lucide-react";
import { useNavigate } from "react-router";
import { useTranslation } from "react-i18next";

import { StatusBadge } from "@/components/ui/base/badges";
import { ListSearchInput } from "@/components/ui/base/list-search-input";
import { Tooltip } from "@/components/ui/base/tooltip";
import { EmptyState } from "@/components/ui/product/empty-state";
import { ShadcnButton, ShadcnDrawer, ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger } from "@/components/ui/shadcn";
import { cn } from "@/lib/utils";
import { workspacePath } from "@/lib/workspace-routes";
import { useCanvasHistoryStore } from "@/stores/canvas/use-canvas-history-store";
import { useCanvasStore } from "@/stores/canvas/use-canvas-store";

type TimelineItem = {
    id: string;
    title: string;
    isDeleted: boolean;
    createdAt: string;
    updatedAt: string;
    deletedAt?: string;
    nodeCount: number;
    timelineTime: string;
};

export function CanvasHistoryDrawer({ open, onClose }: { open: boolean; onClose: () => void }) {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const activeProjects = useCanvasStore((state) => state.projects);
    const deletedProjects = useCanvasHistoryStore((state) => state.deletedProjects);
    const removeDeletedItem = useCanvasHistoryStore((state) => state.removeDeletedHistoryItem);
    const clearDeletedHistory = useCanvasHistoryStore((state) => state.clearDeletedHistory);
    const [keyword, setKeyword] = useState("");
    const [filter, setFilter] = useState<"all" | "active" | "deleted">("all");
    const [clearConfirmOpen, setClearConfirmOpen] = useState(false);

    const timelineItems = useMemo<TimelineItem[]>(() => {
        const activeList: TimelineItem[] = activeProjects.map((p) => ({
            id: p.id,
            title: p.title || t("canvasB.common.untitledCanvas"),
            isDeleted: false,
            createdAt: p.createdAt || p.updatedAt || new Date().toISOString(),
            updatedAt: p.updatedAt || new Date().toISOString(),
            nodeCount: p.nodes?.length || 0,
            timelineTime: p.createdAt || p.updatedAt || new Date().toISOString(),
        }));

        const deletedList: TimelineItem[] = deletedProjects.map((d) => ({
            id: d.id,
            title: d.title || t("canvasB.common.untitledCanvas"),
            isDeleted: true,
            createdAt: d.createdAt,
            updatedAt: d.updatedAt,
            deletedAt: d.deletedAt,
            nodeCount: d.nodeCount,
            timelineTime: d.deletedAt || d.createdAt,
        }));

        const all = [...activeList, ...deletedList];
        all.sort((a, b) => new Date(b.timelineTime).getTime() - new Date(a.timelineTime).getTime());
        return all;
    }, [activeProjects, deletedProjects, t]);

    const filteredItems = useMemo(() => {
        const q = keyword.trim().toLowerCase();
        return timelineItems.filter((item) => {
            if (filter === "active" && item.isDeleted) return false;
            if (filter === "deleted" && !item.isDeleted) return false;
            if (!q) return true;
            return item.title.toLowerCase().includes(q);
        });
    }, [filter, keyword, timelineItems]);

    const openProject = (id: string) => {
        navigate(workspacePath(`/canvas/${id}`));
        onClose();
    };

    return (
        <ShadcnDrawer
            open={open}
            onOpenChange={(nextOpen) => {
                if (!nextOpen) onClose();
            }}
            width={460}
            className="workspace-drawer canvas-history-drawer"
            title={
                <span className="flex items-center gap-2">
                    <History className="size-4 text-[var(--workspace-accent)]" />
                    <span>{t("canvasB.historyDrawer.title")}</span>
                </span>
            }
            headerExtra={
                deletedProjects.length > 0 ? (
                    <ShadcnPopover open={clearConfirmOpen} onOpenChange={setClearConfirmOpen}>
                        <ShadcnPopoverTrigger asChild>
                            <ShadcnButton variant="ghost" size="xs" className="text-red-400 hover:bg-red-500/10 hover:text-red-300">
                                <Trash2 className="size-3.5" />
                                <span>{t("canvasB.historyDrawer.clearDeleted")}</span>
                            </ShadcnButton>
                        </ShadcnPopoverTrigger>
                        <ShadcnPopoverContent align="end" className="w-64 space-y-3 p-3.5">
                            <p className="text-xs leading-relaxed text-[var(--user-ink)]">{t("canvasB.historyDrawer.clearConfirm")}</p>
                            <div className="flex justify-end gap-2">
                                <ShadcnButton variant="outline" size="xs" onClick={() => setClearConfirmOpen(false)}>
                                    {t("common.cancel")}
                                </ShadcnButton>
                                <ShadcnButton
                                    variant="destructive"
                                    size="xs"
                                    onClick={() => {
                                        clearDeletedHistory();
                                        setClearConfirmOpen(false);
                                    }}
                                >
                                    {t("canvasB.common.clear")}
                                </ShadcnButton>
                            </div>
                        </ShadcnPopoverContent>
                    </ShadcnPopover>
                ) : null
            }
        >
            <div className="space-y-4">
                <div className="space-y-3">
                    <ListSearchInput value={keyword} onValueChange={setKeyword} placeholder={t("canvasB.historyDrawer.searchPlaceholder")} aria-label={t("canvasB.historyDrawer.searchPlaceholder")} className="w-full" />
                    <div className="flex items-center gap-2 text-xs">
                        <button
                            type="button"
                            className={cn(
                                "cursor-pointer rounded-lg px-3 py-2 font-medium transition-[color,background-color,border-color,box-shadow] duration-150",
                                filter === "all"
                                    ? "!bg-stone-900 !text-white shadow-sm dark:!bg-stone-100 dark:!text-stone-900 font-semibold"
                                    : "bg-stone-100 text-stone-700 hover:bg-stone-200 dark:bg-stone-800 dark:text-stone-300 dark:hover:bg-stone-700",
                            )}
                            onClick={() => setFilter("all")}
                        >
                            {t("canvasB.historyDrawer.filterAll", { count: timelineItems.length })}
                        </button>
                        <button
                            type="button"
                            className={cn(
                                "cursor-pointer rounded-lg px-3 py-2 font-medium transition-[color,background-color,border-color,box-shadow] duration-150",
                                filter === "active"
                                    ? "!bg-emerald-600 !text-white shadow-sm font-semibold"
                                    : "border border-emerald-200/60 bg-emerald-50 text-emerald-800 hover:bg-emerald-100 dark:border-emerald-800/50 dark:bg-emerald-950/40 dark:text-emerald-300",
                            )}
                            onClick={() => setFilter("active")}
                        >
                            {t("canvasB.historyDrawer.filterActive", { count: activeProjects.length })}
                        </button>
                        <button
                            type="button"
                            className={cn(
                                "cursor-pointer rounded-lg px-3 py-2 font-medium transition-[color,background-color,border-color,box-shadow] duration-150",
                                filter === "deleted" ? "!bg-rose-600 !text-white shadow-sm font-semibold" : "border border-rose-200/60 bg-rose-50 text-rose-800 hover:bg-rose-100 dark:border-rose-800/50 dark:bg-rose-950/40 dark:text-rose-300",
                            )}
                            onClick={() => setFilter("deleted")}
                        >
                            {t("canvasB.historyDrawer.filterDeleted", { count: deletedProjects.length })}
                        </button>
                    </div>
                </div>

                {filteredItems.length === 0 ? (
                    <EmptyState description={t("canvasB.historyDrawer.empty")} />
                ) : (
                    <div className="space-y-3 pt-1">
                        {filteredItems.map((item) => {
                            const isDeleted = item.isDeleted;
                            return (
                                <div key={item.id + (item.deletedAt || "")} className="group relative">
                                    <div
                                        className={cn(
                                            "rounded-xl border p-4 shadow-sm transition-colors duration-150",
                                            isDeleted
                                                ? "border-rose-200/90 bg-rose-50/50 hover:border-rose-300 dark:border-rose-900/40 dark:bg-rose-950/20"
                                                : "border-stone-200 bg-white hover:border-stone-300 dark:border-stone-800 dark:bg-stone-900/70 dark:hover:border-stone-700",
                                        )}
                                    >
                                        <div className="flex items-start justify-between gap-2">
                                            <div className="min-w-0 flex-1 space-y-2">
                                                <div className="flex items-center gap-2">
                                                    {isDeleted ? (
                                                        <span className="truncate text-sm font-semibold text-stone-500 line-through decoration-rose-500/80 decoration-2 dark:text-stone-400" title={item.title}>
                                                            {item.title}
                                                        </span>
                                                    ) : (
                                                        <button
                                                            type="button"
                                                            className="truncate text-left text-sm font-semibold text-stone-900 transition-colors hover:text-blue-600 dark:text-stone-100 dark:hover:text-blue-400"
                                                            onClick={() => openProject(item.id)}
                                                            title={item.title}
                                                        >
                                                            {item.title}
                                                        </button>
                                                    )}
                                                    {isDeleted ? (
                                                        <StatusBadge tone="error" size="sm" label={t("canvasB.historyDrawer.deleted")} className="m-0" />
                                                    ) : (
                                                        <StatusBadge tone="success" size="sm" label={t("canvasB.historyDrawer.active")} className="m-0" />
                                                    )}
                                                </div>

                                                <div className="space-y-1 text-xs text-stone-600 dark:text-stone-300">
                                                    <div className="flex items-center gap-2">
                                                        <Clock3 className="size-3.5 shrink-0 text-stone-400" />
                                                        <span>{t("canvasB.historyDrawer.createdAt", { time: formatTimelineDate(item.createdAt) })}</span>
                                                    </div>
                                                    {isDeleted && item.deletedAt ? (
                                                        <div className="flex items-center gap-2 font-medium text-rose-600 dark:text-rose-400">
                                                            <Trash2 className="size-3.5 shrink-0 text-rose-500" />
                                                            <span>{t("canvasB.historyDrawer.deletedAt", { time: formatTimelineDate(item.deletedAt) })}</span>
                                                        </div>
                                                    ) : (
                                                        <div className="flex items-center gap-2 text-stone-500 dark:text-stone-400">
                                                            <Clock className="size-3.5 shrink-0 text-stone-400" />
                                                            <span>{t("canvasB.historyDrawer.updatedAt", { time: formatTimelineDate(item.updatedAt) })}</span>
                                                        </div>
                                                    )}
                                                    <div className="pt-0.5 text-[var(--fs-label)] text-stone-500 dark:text-stone-400">{t("canvasB.historyDrawer.nodeCount", { count: item.nodeCount })}</div>
                                                </div>
                                            </div>

                                            <div className="flex shrink-0 items-center gap-1 pt-0.5">
                                                {!isDeleted ? (
                                                    <ShadcnButton variant="ghost" size="icon" className="size-7" onClick={() => openProject(item.id)} title={t("canvasB.historyDrawer.openCanvas")} aria-label={t("canvasB.historyDrawer.openCanvas")}>
                                                        <ExternalLink className="size-4 text-stone-500 hover:text-stone-800 dark:text-stone-400 dark:hover:text-stone-100" />
                                                    </ShadcnButton>
                                                ) : (
                                                    <Tooltip title={t("canvasB.historyDrawer.removeRecord")}>
                                                        <ShadcnButton
                                                            variant="ghost"
                                                            size="icon"
                                                            className="size-7 text-red-400 hover:bg-red-500/10 hover:text-red-300"
                                                            onClick={() => removeDeletedItem(item.id)}
                                                            aria-label={t("canvasB.historyDrawer.removeRecord")}
                                                        >
                                                            <X className="size-4" />
                                                        </ShadcnButton>
                                                    </Tooltip>
                                                )}
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>
        </ShadcnDrawer>
    );
}

function formatTimelineDate(isoString: string) {
    if (!isoString) return "--";
    const date = new Date(isoString);
    if (!Number.isFinite(date.getTime())) return "--";
    return `${date.getFullYear()}/${String(date.getMonth() + 1).padStart(2, "0")}/${String(date.getDate()).padStart(2, "0")} ${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}
