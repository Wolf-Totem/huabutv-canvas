import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { canvasThemes } from "@/lib/canvas-theme";
import { cn } from "@/lib/utils";
import { useActiveTheme } from "@/stores/canvas/use-canvas-theme-store";

export type CanvasCreateCommand = {
    id: string;
    label: string;
    icon: ReactNode;
    badge?: string;
    section: "node" | "workflow" | "project" | "resource";
    onClick: () => void;
};

/**
 * 添加节点菜单：节点网格无边框，靠表面明度分层；
 * 工作流与导入资源合并到底部浅底轨道，hover 时提亮为浮层表面。
 */
export function CanvasCreateMenu({ commands }: { commands: CanvasCreateCommand[] }) {
    const { t } = useTranslation();
    const themeKey = useActiveTheme();
    const theme = canvasThemes[themeKey];
    const isDark = themeKey === "dark";
    const projectCommands = commands.filter((command) => command.section === "project");
    const nodeCommands = commands.filter((command) => command.section === "node");
    const coreIds = new Set(["text", "image", "video", "audio"]);
    const coreCommands = nodeCommands.filter((command) => coreIds.has(command.id));
    const extraCommands = nodeCommands.filter((command) => !coreIds.has(command.id));
    const footerCommands = [...commands.filter((command) => command.section === "workflow"), ...commands.filter((command) => command.section === "resource")];
    const vars = {
        "--create-hover": theme.toolbar.itemHover,
        "--create-chip": theme.toolbar.itemHover,
        "--create-chip-hover": theme.toolbar.activeBg,
        "--create-track": theme.toolbar.itemHover,
        "--create-track-hover": isDark ? theme.toolbar.activeBg : theme.spatial.elevated,
        "--create-track-hover-shadow": isDark ? "none" : "var(--shadow-xs)",
        "--tw-ring-color": theme.node.muted,
        color: theme.node.text,
    } as CSSProperties;

    return (
        <div className="flex flex-col gap-2" style={vars}>
            <header className="flex h-7 items-center justify-between gap-2 px-1.5">
                <h2 className="font-semibold leading-none" style={{ fontSize: "var(--fs-ui)" }}>
                    {t("canvasA.createMenu.title")}
                </h2>
                {projectCommands.map((command) => (
                    <button
                        key={command.id}
                        type="button"
                        className="inline-flex h-6 min-w-0 items-center gap-1 rounded-lg px-2 font-medium outline-none transition-colors hover:bg-[var(--create-chip-hover)] focus-visible:ring-2 cursor-pointer [&_svg]:size-3.5"
                        style={{ color: theme.node.muted, background: "var(--create-chip)", fontSize: "var(--fs-label)" }}
                        title={command.label}
                        onMouseDown={(event) => event.stopPropagation()}
                        onClick={command.onClick}
                    >
                        {command.icon}
                        <span className="whitespace-nowrap">{command.label}</span>
                    </button>
                ))}
            </header>

            {coreCommands.length ? (
                <div role="group" aria-label="核心创作节点" className="grid grid-cols-2 gap-1.5">
                    {coreCommands.map((command) => (
                        <button
                            key={command.id}
                            type="button"
                            className="group flex h-11 min-w-0 items-center gap-2.5 rounded-xl border px-2.5 text-left outline-none transition-colors hover:bg-[var(--create-hover)] focus-visible:ring-2 cursor-pointer"
                            style={{ borderColor: theme.toolbar.border, background: isDark ? "rgba(255,255,255,0.02)" : "rgba(15,17,21,0.015)" }}
                            title={command.label}
                            onMouseDown={(event) => event.stopPropagation()}
                            onClick={command.onClick}
                        >
                            <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-[var(--create-chip)] transition-colors group-hover:bg-[var(--create-chip-hover)] [&_svg]:size-4 [&_svg]:stroke-[1.75]">{command.icon}</span>
                            <span className="min-w-0 flex-1 truncate text-[13px] font-medium leading-none">{command.label}</span>
                        </button>
                    ))}
                </div>
            ) : null}

            {extraCommands.length ? (
                <div role="group" aria-label={t("canvasA.createMenu.nodesGroup")} className="grid grid-cols-2 gap-1">
                    {extraCommands.map((command) => (
                        <button
                            key={command.id}
                            type="button"
                            className="group relative flex h-9 min-w-0 items-center gap-2 rounded-xl px-2 text-left outline-none transition-colors hover:bg-[var(--create-hover)] focus-visible:ring-2 cursor-pointer"
                            title={command.badge ? t("canvasA.createMenu.commandWithBadge", { label: command.label, badge: command.badge }) : command.label}
                            onMouseDown={(event) => event.stopPropagation()}
                            onClick={command.onClick}
                        >
                            <span className="grid size-6 shrink-0 place-items-center rounded-lg text-current opacity-75 transition-opacity group-hover:opacity-100 [&_svg]:size-4 [&_svg]:stroke-[1.75]">{command.icon}</span>
                            <span className="min-w-0 flex-1 truncate text-xs font-medium leading-none">{command.label}</span>
                            {command.badge ? (
                                <span className="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium leading-none" style={{ color: theme.node.muted, background: "var(--create-chip)" }}>
                                    {command.badge}
                                </span>
                            ) : null}
                        </button>
                    ))}
                </div>
            ) : null}

            {footerCommands.length ? (
                <div role="group" aria-label={t("canvasA.createMenu.footerGroup")} className="mt-1 grid gap-1 rounded-xl p-1" style={{ background: "var(--create-track)", gridTemplateColumns: `repeat(${footerCommands.length}, minmax(0, 1fr))` }}>
                    {footerCommands.map((command) => (
                        <button
                            key={command.id}
                            type="button"
                            className={cn(
                                "group flex h-8 min-w-0 items-center justify-center gap-1.5 rounded-lg px-2 font-medium outline-none transition-[background-color,box-shadow] hover:bg-[var(--create-track-hover)] hover:shadow-[var(--create-track-hover-shadow)] focus-visible:ring-2 cursor-pointer",
                                "[&_svg]:size-3.5",
                            )}
                            style={{ fontSize: "var(--fs-caption)" }}
                            title={command.label}
                            onMouseDown={(event) => event.stopPropagation()}
                            onClick={command.onClick}
                        >
                            <span className="grid shrink-0 place-items-center opacity-75 transition-opacity group-hover:opacity-100">{command.icon}</span>
                            <span className="truncate">{command.label}</span>
                        </button>
                    ))}
                </div>
            ) : null}
        </div>
    );
}
