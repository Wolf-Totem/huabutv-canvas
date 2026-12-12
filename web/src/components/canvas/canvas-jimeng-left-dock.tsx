import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Box, FolderOpen, Image as ImageIcon, LayoutGrid, Music2, PanelTop, Type, Upload, UserRound, Video, Workflow } from "lucide-react";

import { CanvasCreateMenu, type CanvasCreateCommand } from "@/components/canvas/canvas-create-menu";
import { canvasThemes } from "@/lib/canvas-theme";
import { useActiveTheme } from "@/stores/canvas/use-canvas-theme-store";

type CanvasJimengLeftDockProps = {
    isProjectLinked: boolean;
    createCommands: CanvasCreateCommand[];
    onAddText: () => void;
    onAddImage: () => void;
    onAddVideo: () => void;
    onAddAudio: () => void;
    onAddFrame: () => void;
    onOpenCharacters: () => void;
    onOpenPrevis: () => void;
    onAddWorkflow: () => void;
    onOpenAssets: () => void;
    onUpload: () => void;
};

type RailItem = {
    id: string;
    label: string;
    icon: ReactNode;
    onClick: () => void;
};

/**
 * 即梦风画布左侧悬浮竖向创建栏：
 * 收起态仅保留精致极简图标胶囊，悬停时右侧浮出清晰中文标签；
 * 顺序 1:1 对标即梦无限画布（文本 / 图片 / 视频 / 音乐 / 画板 / 主体 / 3D / 更多 | 工作流 / 资产库 / 上传）。
 */
export function CanvasJimengLeftDock({ isProjectLinked, createCommands, onAddText, onAddImage, onAddVideo, onAddAudio, onAddFrame, onOpenCharacters, onOpenPrevis, onAddWorkflow, onOpenAssets, onUpload }: CanvasJimengLeftDockProps) {
    const themeName = useActiveTheme();
    const theme = canvasThemes[themeName];
    const [hovered, setHovered] = useState(false);
    const [moreOpen, setMoreOpen] = useState(false);
    const rootRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!moreOpen) return;
        const onPointerDown = (event: PointerEvent) => {
            if (rootRef.current?.contains(event.target as Node)) return;
            setMoreOpen(false);
        };
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape") setMoreOpen(false);
        };
        document.addEventListener("pointerdown", onPointerDown, true);
        document.addEventListener("keydown", onKeyDown, true);
        return () => {
            document.removeEventListener("pointerdown", onPointerDown, true);
            document.removeEventListener("keydown", onKeyDown, true);
        };
    }, [moreOpen]);

    const primaryItems: RailItem[] = [
        { id: "text", label: "文本", icon: <Type />, onClick: onAddText },
        { id: "image", label: "图片", icon: <ImageIcon />, onClick: onAddImage },
        { id: "video", label: "视频", icon: <Video />, onClick: onAddVideo },
        { id: "audio", label: "音乐", icon: <Music2 />, onClick: onAddAudio },
        { id: "frame", label: "画板", icon: <PanelTop />, onClick: onAddFrame },
        { id: "character", label: "主体", icon: <UserRound />, onClick: onOpenCharacters },
        { id: "previs", label: "3D", icon: <Box />, onClick: onOpenPrevis },
    ];

    const resourceItems: RailItem[] = [
        { id: "workflow", label: "工作流", icon: <Workflow />, onClick: onAddWorkflow },
        ...(!isProjectLinked ? [{ id: "assets", label: "资产库", icon: <FolderOpen />, onClick: onOpenAssets }] : []),
        { id: "upload", label: "上传", icon: <Upload />, onClick: onUpload },
    ];

    const wrappedCommands = createCommands.map((cmd) => ({
        ...cmd,
        onClick: () => {
            setMoreOpen(false);
            cmd.onClick();
        },
    }));

    const isDark = themeName === "dark";
    const dockStyle: CSSProperties = {
        background: isDark ? "rgba(21, 21, 24, 0.94)" : "rgba(255, 255, 255, 0.96)",
        borderColor: isDark ? "rgba(255, 255, 255, 0.09)" : "rgba(15, 17, 21, 0.1)",
        color: theme.node.text,
        boxShadow: isDark ? "0 18px 40px -18px rgba(0, 0, 0, 0.78)" : "0 12px 32px -16px rgba(15, 17, 21, 0.16)",
    };

    const renderButton = (item: RailItem, active = false) => (
        <button
            key={item.id}
            type="button"
            title={item.label}
            aria-label={item.label}
            aria-expanded={item.id === "more" ? moreOpen : undefined}
            className="group relative flex h-9 w-9 items-center justify-center rounded-xl transition-colors duration-150 outline-none focus-visible:ring-2 cursor-pointer"
            style={
                {
                    background: active ? theme.toolbar.activeBg : "transparent",
                    color: active ? theme.node.text : theme.node.muted,
                    "--tw-ring-color": theme.node.muted,
                } as CSSProperties
            }
            onMouseEnter={(event) => {
                if (!active) {
                    event.currentTarget.style.background = theme.toolbar.itemHover;
                    event.currentTarget.style.color = theme.node.text;
                }
            }}
            onMouseLeave={(event) => {
                if (!active) {
                    event.currentTarget.style.background = "transparent";
                    event.currentTarget.style.color = theme.node.muted;
                }
            }}
            onClick={() => {
                if (item.id !== "more") setMoreOpen(false);
                item.onClick();
            }}
        >
            <span className="[&_svg]:size-[17px] [&_svg]:stroke-[1.75]">{item.icon}</span>
            {hovered && !moreOpen ? (
                <span
                    className="pointer-events-none absolute left-[46px] top-1/2 -translate-y-1/2 whitespace-nowrap rounded-lg px-2 py-1 text-xs font-medium transition-opacity duration-150"
                    style={{
                        color: isDark ? "rgba(245, 245, 247, 0.86)" : "rgba(17, 17, 19, 0.85)",
                        textShadow: isDark ? "0 1px 6px rgba(0, 0, 0, 0.85)" : "0 1px 6px rgba(255, 255, 255, 0.9)",
                    }}
                >
                    {item.label}
                </span>
            ) : null}
        </button>
    );

    return (
        <aside
            ref={rootRef}
            data-canvas-no-zoom
            aria-label="画布快捷创建栏"
            className="pointer-events-auto absolute left-3.5 top-1/2 z-[var(--z-toolbar)] hidden -translate-y-1/2 md:flex"
            onMouseEnter={() => setHovered(true)}
            onMouseLeave={() => setHovered(false)}
            onPointerDown={(event) => event.stopPropagation()}
            onWheel={(event) => event.stopPropagation()}
        >
            <div className="flex flex-col items-center gap-1 rounded-2xl border p-1.5 backdrop-blur-xl" style={dockStyle}>
                {primaryItems.map((item) => renderButton(item))}
                {renderButton(
                    {
                        id: "more",
                        label: "更多",
                        icon: <LayoutGrid />,
                        onClick: () => setMoreOpen((open) => !open),
                    },
                    moreOpen,
                )}
                <div role="separator" className="my-1 h-px w-6" style={{ background: theme.toolbar.border }} />
                {resourceItems.map((item) => renderButton(item))}
            </div>

            {moreOpen ? (
                <div className="ml-2.5 w-[328px] max-h-[calc(100dvh-120px)] overflow-y-auto rounded-2xl border p-2.5 backdrop-blur-2xl thin-scrollbar" style={dockStyle}>
                    <CanvasCreateMenu commands={wrappedCommands} />
                </div>
            ) : null}
        </aside>
    );
}
