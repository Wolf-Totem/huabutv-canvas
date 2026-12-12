import { ArrowUpRight, CircleAlert, Clapperboard, Copy, Download, Ellipsis, ImageOff, ImagePlus, LoaderCircle, Maximize2, Play, RefreshCw, RotateCcw, Search, Sparkles, SquarePen, Wand2, X } from "lucide-react";
import { memo, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";

import { WorkspaceNoResultsState } from "@/components/layout/workspace-state";
import { SegmentedControl } from "@/components/ui/base/segmented-control/segmented-control";
import { ShadcnButton, ShadcnDropdownMenu, ShadcnDropdownMenuContent, ShadcnDropdownMenuItem, ShadcnDropdownMenuTrigger, ShadcnInput, ShadcnSimpleTooltip } from "@/components/ui/shadcn";
import { RelativeTime } from "@/components/ui/product/relative-time";
import { curatedInspirations } from "@/lib/inspirations/catalog";
import { cn } from "@/lib/utils";
import { getPublicInspirationFeed, type InspirationFeedEntry } from "@/services/api/inspiration-feed";
import type { GenerationTask } from "@/services/api/task-center";
import type { WorkbenchKind, WorkbenchTool } from "@/services/api/workbench";

import type { WorkbenchOutput } from "./workbench-batches";

export type GalleryTile =
    | { type: "output"; key: string; output: WorkbenchOutput; task: GenerationTask }
    | { type: "active"; key: string; task: GenerationTask; slot: number }
    | { type: "loading"; key: string; task: GenerationTask }
    | { type: "failed"; key: string; task: GenerationTask }
    | { type: "pending"; key: string; state: "submitting" | "unsubmitted"; error?: string };

export type GalleryBatch = {
    key: string;
    createdAt: string;
    prompt: string;
    toolName?: string;
    modelLabel?: string;
    chips: string[];
    /** 宽高比（宽 / 高），未知时为 undefined，由首张产物的真实尺寸补上。 */
    ratio?: number;
    tiles: GalleryTile[];
    tasks: GenerationTask[];
    outputs: WorkbenchOutput[];
    counts: { done: number; active: number; failed: number; pending: number; total: number };
    resumable: number;
    resumeError?: string;
    submitting: boolean;
    localOnly: boolean;
};

export type GalleryFilter = "all" | "active" | "done" | "failed";

export type GalleryActions = {
    openOutput: (batch: GalleryBatch, output: WorkbenchOutput) => void;
    download: (output: WorkbenchOutput, batch: GalleryBatch) => void;
    useAsReference?: (output: WorkbenchOutput) => void;
    makeVideo?: (output: WorkbenchOutput) => void;
    cancelTask: (task: GenerationTask) => void;
    retryTask: (task: GenerationTask) => void;
    reuse: (batch: GalleryBatch) => void;
    copyPrompt: (batch: GalleryBatch) => void;
    downloadAll: (batch: GalleryBatch) => void;
    cancelBatch: (batch: GalleryBatch) => void;
    retryFailed: (batch: GalleryBatch) => void;
    resume: (batch: GalleryBatch) => void;
    dismiss: (batch: GalleryBatch) => void;
    visible: (batchKey: string) => void;
    measure: (batchKey: string, ratio: number) => void;
};

export function galleryBatchMatches(batch: GalleryBatch, filter: GalleryFilter, query: string) {
    const normalized = query.trim().toLocaleLowerCase();
    if (normalized && !`${batch.prompt} ${batch.toolName || ""}`.toLocaleLowerCase().includes(normalized)) return false;
    if (filter === "active") return batch.counts.active > 0 || batch.submitting;
    if (filter === "done") return batch.counts.done > 0;
    if (filter === "failed") return batch.counts.failed > 0 || batch.resumable > 0;
    return true;
}

function tileMinWidth(ratio?: number) {
    if (!ratio) return 200;
    if (ratio >= 1.3) return 280;
    if (ratio <= 0.8) return 168;
    return 208;
}

function useOnceVisible<T extends Element>(onVisible: () => void) {
    const ref = useRef<T | null>(null);
    const callback = useRef(onVisible);
    callback.current = onVisible;
    useEffect(() => {
        const element = ref.current;
        if (!element) return;
        if (typeof IntersectionObserver === "undefined") {
            callback.current();
            return;
        }
        const observer = new IntersectionObserver(
            (entries) => {
                if (!entries.some((entry) => entry.isIntersecting)) return;
                observer.disconnect();
                callback.current();
            },
            { rootMargin: "480px 0px" },
        );
        observer.observe(element);
        return () => observer.disconnect();
    }, []);
    return ref;
}

const prefersReducedMotion = () => typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;

function TileAction({ label, icon, onClick, primary }: { label: string; icon: ReactNode; onClick: () => void; primary?: boolean }) {
    return (
        <ShadcnSimpleTooltip title={label}>
            <button
                type="button"
                className={cn("wb-tile-action", primary && "is-primary")}
                data-icon-only
                aria-label={label}
                onClick={(event) => {
                    event.stopPropagation();
                    onClick();
                }}
            >
                {icon}
            </button>
        </ShadcnSimpleTooltip>
    );
}

function OutputTile({ batch, tile, kind, actions }: { batch: GalleryBatch; tile: Extract<GalleryTile, { type: "output" }>; kind: WorkbenchKind; actions: GalleryActions }) {
    const { output } = tile;
    const [failed, setFailed] = useState(false);
    const [playing, setPlaying] = useState(false);
    const videoRef = useRef<HTMLVideoElement | null>(null);
    const reportSize = (width: number, height: number) => {
        if (width > 0 && height > 0 && !batch.ratio) actions.measure(batch.key, width / height);
    };
    const preview =
        output.kind === "video" ? (
            output.thumbUrl ? (
                <>
                    <img src={output.thumbUrl} alt="" loading="lazy" onLoad={(event) => reportSize(event.currentTarget.naturalWidth, event.currentTarget.naturalHeight)} onError={() => setFailed(true)} />
                    <video ref={videoRef} className={cn("wb-tile-hover-video", playing && "is-playing")} src={output.url} muted loop playsInline preload="none" onPlaying={() => setPlaying(true)} onPause={() => setPlaying(false)} />
                </>
            ) : (
                <video ref={videoRef} src={output.url} muted loop playsInline preload="metadata" onLoadedMetadata={(event) => reportSize(event.currentTarget.videoWidth, event.currentTarget.videoHeight)} onError={() => setFailed(true)} />
            )
        ) : (
            <img src={output.thumbUrl || output.url} alt={batch.prompt.slice(0, 40) || "生成结果"} loading="lazy" onLoad={(event) => reportSize(event.currentTarget.naturalWidth, event.currentTarget.naturalHeight)} onError={() => setFailed(true)} />
        );
    return (
        <article
            className={cn("wb-tile is-output", output.kind === "video" && "is-video")}
            onMouseEnter={() => {
                const video = videoRef.current;
                if (!video || prefersReducedMotion()) return;
                video.preload = "auto";
                void video.play().catch(() => undefined);
            }}
            onMouseLeave={() => {
                const video = videoRef.current;
                if (!video) return;
                video.pause();
            }}
        >
            {failed ? (
                <span className="wb-tile-state">
                    <ImageOff />
                    <small>预览不可用</small>
                </span>
            ) : (
                preview
            )}
            <button type="button" className="wb-tile-open" aria-label={output.kind === "video" ? "预览视频" : "预览图片"} onClick={() => actions.openOutput(batch, output)} />
            {output.kind === "video" ? (
                <span className="wb-tile-play" aria-hidden>
                    <Play />
                </span>
            ) : null}
            <span className="wb-tile-scrim" aria-hidden />
            <div className="wb-tile-actions">
                <TileAction label="下载" icon={<Download />} onClick={() => actions.download(output, batch)} />
                {kind === "image" && actions.useAsReference && output.resourceId ? <TileAction label="用作参考图" icon={<ImagePlus />} onClick={() => actions.useAsReference?.(output)} /> : null}
                {kind === "image" && actions.makeVideo && output.resourceId ? <TileAction label="做成视频" icon={<Clapperboard />} onClick={() => actions.makeVideo?.(output)} /> : null}
                <TileAction label="查看大图" icon={<Maximize2 />} onClick={() => actions.openOutput(batch, output)} primary />
            </div>
        </article>
    );
}

function ProgressTile({ tile, actions, busy }: { tile: Extract<GalleryTile, { type: "active" }>; actions: GalleryActions; busy: boolean }) {
    const { task } = tile;
    const progress = Math.max(4, Math.min(99, Math.round(task.progress || 0)));
    return (
        <div className="wb-tile is-active" aria-busy="true">
            <span className="wb-tile-shimmer" aria-hidden />
            <span className="wb-tile-state">
                <LoaderCircle className="wb-spin" />
                <strong>{task.status === "queued" ? "排队中" : task.stage || "生成中"}</strong>
                <small>{progress}%</small>
            </span>
            <span className="wb-tile-progress" aria-hidden>
                <span style={{ transform: `translateX(${progress - 100}%)` }} />
            </span>
            {tile.slot === 0 ? (
                <ShadcnSimpleTooltip title="取消这个任务">
                    <button type="button" className="wb-tile-cancel" data-icon-only aria-label="取消任务" disabled={busy} onClick={() => actions.cancelTask(task)}>
                        {busy ? <LoaderCircle className="wb-spin" /> : <X />}
                    </button>
                </ShadcnSimpleTooltip>
            ) : null}
        </div>
    );
}

function FailedTile({ task, actions, busy }: { task: GenerationTask; actions: GalleryActions; busy: boolean }) {
    const cancelled = task.status === "cancelled";
    return (
        <div className={cn("wb-tile is-failed", cancelled && "is-cancelled")}>
            <span className="wb-tile-state">
                <CircleAlert />
                <strong>{cancelled ? "已取消" : "生成失败"}</strong>
                {!cancelled && task.error ? (
                    <small className="wb-tile-error" title={task.error}>
                        {task.error}
                    </small>
                ) : null}
                <ShadcnButton size="xs" variant="outline" disabled={busy} onClick={() => actions.retryTask(task)}>
                    {busy ? <LoaderCircle className="wb-spin size-3.5" /> : <RotateCcw className="size-3.5" />}
                    <span>重新生成</span>
                </ShadcnButton>
            </span>
        </div>
    );
}

const BatchCard = memo(function BatchCard({ batch, kind, actions, busyTaskIds }: { batch: GalleryBatch; kind: WorkbenchKind; actions: GalleryActions; busyTaskIds: ReadonlySet<string> }) {
    const ref = useOnceVisible<HTMLElement>(() => actions.visible(batch.key));
    const { counts } = batch;
    const style = { "--wb-tile-ratio": batch.ratio ? String(batch.ratio) : "1", "--wb-tile-min": `${tileMinWidth(batch.ratio)}px` } as CSSProperties;
    const unit = kind === "image" ? "张" : "条";
    const status =
        batch.submitting && counts.done + counts.failed === 0 && !batch.tasks.length
            ? "正在提交"
            : counts.active
              ? `${counts.done} / ${counts.total} 已完成 · ${counts.active} ${unit}生成中`
              : counts.failed || batch.resumable
                ? `${counts.done} / ${counts.total} 已完成`
                : `${counts.total} ${unit}`;
    const menuItems = [
        ...(counts.active ? [{ key: "cancel", label: "取消未完成的任务" }] : []),
        ...(counts.failed ? [{ key: "retry", label: "重新生成失败项" }] : []),
        ...(batch.resumable ? [{ key: "resume", label: `继续提交剩余 ${batch.resumable} 个` }] : []),
        ...(batch.localOnly && !batch.submitting ? [{ key: "dismiss", label: "移除这组记录" }] : []),
    ];
    return (
        <article ref={ref} className="wb-batch" aria-label={batch.prompt.slice(0, 60) || "生成批次"}>
            <header className="wb-batch-head">
                <div className="wb-batch-meta">
                    <RelativeTime value={batch.createdAt} />
                    {batch.toolName ? <span>{batch.toolName}</span> : null}
                    {batch.modelLabel ? <span>{batch.modelLabel}</span> : null}
                </div>
                <div className="wb-batch-actions">
                    {batch.tasks.length ? (
                        <ShadcnSimpleTooltip title="复用这组的场景、素材和参数">
                            <button type="button" className="wb-icon-button" data-icon-only aria-label="复用参数" onClick={() => actions.reuse(batch)}>
                                <SquarePen />
                            </button>
                        </ShadcnSimpleTooltip>
                    ) : null}
                    <ShadcnSimpleTooltip title="复制提示词">
                        <button type="button" className="wb-icon-button" data-icon-only aria-label="复制提示词" disabled={!batch.prompt} onClick={() => actions.copyPrompt(batch)}>
                            <Copy />
                        </button>
                    </ShadcnSimpleTooltip>
                    {batch.outputs.length ? (
                        <ShadcnSimpleTooltip title={batch.outputs.length > 1 ? `下载全部 ${batch.outputs.length} 个` : "下载"}>
                            <button type="button" className="wb-icon-button" data-icon-only aria-label="下载全部" onClick={() => actions.downloadAll(batch)}>
                                <Download />
                            </button>
                        </ShadcnSimpleTooltip>
                    ) : null}
                    {menuItems.length ? (
                        <ShadcnDropdownMenu>
                            <ShadcnDropdownMenuTrigger asChild>
                                <button type="button" className="wb-icon-button" data-icon-only aria-label="更多操作">
                                    <Ellipsis />
                                </button>
                            </ShadcnDropdownMenuTrigger>
                            <ShadcnDropdownMenuContent align="end">
                                {menuItems.map((item) => (
                                    <ShadcnDropdownMenuItem
                                        key={item.key}
                                        destructive={item.key === "cancel" || item.key === "dismiss"}
                                        onSelect={() => {
                                            if (item.key === "cancel") actions.cancelBatch(batch);
                                            if (item.key === "retry") actions.retryFailed(batch);
                                            if (item.key === "resume") actions.resume(batch);
                                            if (item.key === "dismiss") actions.dismiss(batch);
                                        }}
                                    >
                                        {item.label}
                                    </ShadcnDropdownMenuItem>
                                ))}
                            </ShadcnDropdownMenuContent>
                        </ShadcnDropdownMenu>
                    ) : null}
                </div>
            </header>
            <p className="wb-batch-prompt" title={batch.prompt}>
                {batch.prompt || "（无提示词）"}
            </p>
            <div className="wb-batch-tags">
                {batch.chips.map((chip) => (
                    <span key={chip} className="wb-tag">
                        {chip}
                    </span>
                ))}
                <span className={cn("wb-batch-status", counts.active && "is-active", (counts.failed || batch.resumable) && !counts.active && "is-warning")}>{status}</span>
            </div>
            {batch.resumable ? (
                <div className="wb-batch-notice" role="status">
                    <CircleAlert />
                    <span>
                        还有 {batch.resumable} 个任务没有提交{batch.resumeError ? `：${batch.resumeError}` : ""}
                    </span>
                    <ShadcnButton size="xs" variant="outline" onClick={() => actions.resume(batch)}>
                        继续提交
                    </ShadcnButton>
                </div>
            ) : null}
            <div className="wb-tiles" style={style}>
                {batch.tiles.map((tile) =>
                    tile.type === "output" ? (
                        <OutputTile key={tile.key} batch={batch} tile={tile} kind={kind} actions={actions} />
                    ) : tile.type === "active" ? (
                        <ProgressTile key={tile.key} tile={tile} actions={actions} busy={busyTaskIds.has(tile.task.id)} />
                    ) : tile.type === "failed" ? (
                        <FailedTile key={tile.key} task={tile.task} actions={actions} busy={busyTaskIds.has(tile.task.id)} />
                    ) : tile.type === "loading" ? (
                        <div key={tile.key} className="wb-tile is-active" aria-busy="true">
                            <span className="wb-tile-shimmer" aria-hidden />
                        </div>
                    ) : (
                        <div key={tile.key} className={cn("wb-tile", tile.state === "submitting" ? "is-active" : "is-pending")} aria-busy={tile.state === "submitting"}>
                            {tile.state === "submitting" ? <span className="wb-tile-shimmer" aria-hidden /> : null}
                            <span className="wb-tile-state">
                                {tile.state === "submitting" ? <LoaderCircle className="wb-spin" /> : <CircleAlert />}
                                <strong>{tile.state === "submitting" ? "提交中" : "未提交"}</strong>
                            </span>
                        </div>
                    ),
                )}
            </div>
        </article>
    );
});

const STUDIO_STYLE_CHIPS: Record<WorkbenchKind, Array<{ label: string; prompt: string }>> = {
    image: [
        { label: "电影级人像", prompt: "电影级特写人像，雨夜霓虹冷暖双色光影，浅景深胶片颗粒，85mm 镜头，皮肤质感与眼神光真实细腻，超高清 8K" },
        { label: "赛博霓虹城", prompt: "未来东方赛博朋克雨夜都市，立体高架与全息霓虹灯牌，潮湿地面镜面倒影，广角电影构图，极强视觉冲击力" },
        { label: "东方国风意境", prompt: "东方新中式玄幻意境，云雾缭绕的悬崖古阁，金红晚霞穿透云海，青绿山水与琉璃瓦细节精致，大片宽银幕光影" },
        { label: "科幻概念场景", prompt: "史诗级太空歌剧概念艺术，巨型环形空间站俯瞰蔚蓝行星，金属反光与体积光束，IMAX 电影美术质感" },
    ],
    video: [
        { label: "电影推镜开场", prompt: "电影级缓慢推镜，雨夜天台霓虹闪烁，主角伫立风中缓缓回头直视镜头，发丝与雨滴慢动作飞舞，强对比青橙电影色调" },
        { label: "一镜到底穿梭", prompt: "高速无人机一镜到底穿梭，从摩天大楼霓虹立面俯冲穿过云雾与车流，动态模糊与镜头光晕拉满，极致科幻大片感" },
        { label: "古风衣袂飘扬", prompt: "中景环绕运镜，月下竹林剑客衣袂随风翻飞，落叶与薄雾在逆光中缓缓飘散，电影级 24fps 质感" },
        { label: "微观流体奇观", prompt: "超高速微距摄影，液态鎏金与深海蓝光在暗黑空间碰撞绽放，波纹与粒子悬浮扩散，顶级商业视觉大片" },
    ],
};

type StudioShowcaseItem = {
    id: string;
    title: string;
    description: string;
    image: string;
    prompt: string;
    credit?: string;
};

let cachedStudioFeedEntries: InspirationFeedEntry[] | null = null;
let inflightStudioFeed: Promise<InspirationFeedEntry[]> | null = null;

function loadStudioFeedEntries(): Promise<InspirationFeedEntry[]> {
    if (cachedStudioFeedEntries) return Promise.resolve(cachedStudioFeedEntries);
    if (!inflightStudioFeed) {
        inflightStudioFeed = getPublicInspirationFeed()
            .then((feed) => {
                cachedStudioFeedEntries = feed.entries || [];
                return cachedStudioFeedEntries;
            })
            .catch(() => [])
            .finally(() => {
                inflightStudioFeed = null;
            });
    }
    return inflightStudioFeed;
}

function StudioInspirationShowcase({ kind, modelCount, onUseInspiration, onOpenLibrary }: { kind: WorkbenchKind; modelCount?: number; onUseInspiration?: (prompt: string, title?: string) => void; onOpenLibrary: () => void }) {
    const [feedEntries, setFeedEntries] = useState<InspirationFeedEntry[]>(() => cachedStudioFeedEntries || []);
    useEffect(() => {
        if (cachedStudioFeedEntries) return;
        let cancelled = false;
        void loadStudioFeedEntries().then((entries) => {
            if (!cancelled && entries.length) setFeedEntries(entries);
        });
        return () => {
            cancelled = true;
        };
    }, []);

    const items = useMemo<StudioShowcaseItem[]>(() => {
        const remoteEntries = feedEntries
            .filter((entry) => entry.mode === kind && entry.image && entry.prompt)
            .map((entry) => ({
                id: `feed-${entry.id}`,
                title: entry.title,
                description: entry.description || "",
                image: entry.image,
                prompt: entry.prompt,
                credit: entry.credit,
            }));
        const localEntries = curatedInspirations
            .filter((entry) => entry.mode === kind && entry.image && entry.prompt)
            .map((entry, idx) => ({
                id: `curated-${idx}-${entry.title}`,
                title: entry.title,
                description: entry.description || "",
                image: entry.image,
                prompt: entry.prompt,
                credit: entry.credit,
            }));
        const seen = new Set<string>();
        const merged: StudioShowcaseItem[] = [];
        for (const item of [...remoteEntries, ...localEntries]) {
            const key = item.image || item.title;
            if (seen.has(key)) continue;
            seen.add(key);
            merged.push(item);
            if (merged.length >= 25) break;
        }
        return merged;
    }, [feedEntries, kind]);

    const bannerCover = kind === "image" ? "/short-drama-styles/space-opera.jpg" : "/short-drama-styles/cyberpunk-neon.jpg";
    const styleChips = STUDIO_STYLE_CHIPS[kind];

    return (
        <div className="wb-inspiration-stage">
            <div className="wb-studio-banner">
                <img src={bannerCover} alt="" className="wb-studio-banner-bg" aria-hidden="true" />
                <div className="wb-studio-banner-scrim" aria-hidden="true" />
                <div className="wb-studio-banner-content">
                    <div className="wb-studio-banner-top">
                        <span className="wb-studio-banner-pill">
                            <Sparkles className="size-3.5" aria-hidden="true" />
                            <span>
                                {kind === "image" ? "视觉生图工坊" : "影视视频工坊"}
                                {modelCount ? ` · ${modelCount} 款模型在线` : ""}
                            </span>
                        </span>
                        <button type="button" className="wb-studio-template-btn" onClick={onOpenLibrary}>
                            <Wand2 className="size-3.5" aria-hidden="true" />
                            <span>专业场景模板</span>
                        </button>
                    </div>
                    <h3 className="wb-studio-banner-title">{kind === "image" ? "挑选灵感一键复刻，或直接在下方描述你的画面" : "电影级动态视觉工坊，点选案例一键填入同款运镜"}</h3>
                    <div className="wb-studio-chip-row" role="group" aria-label="快捷风格灵感">
                        {styleChips.map((chip) => (
                            <button key={chip.label} type="button" className="wb-studio-style-chip" onClick={() => onUseInspiration?.(chip.prompt, chip.label)}>
                                <span>+ {chip.label}</span>
                            </button>
                        ))}
                    </div>
                </div>
            </div>

            <div className="wb-inspiration-grid" aria-label={kind === "image" ? "图片灵感广场" : "视频灵感广场"}>
                {items.map((item) => (
                    <article key={item.id} className={cn("wb-inspiration-card", kind === "video" && "is-video")} onClick={() => onUseInspiration?.(item.prompt, item.title)}>
                        <div className="wb-inspiration-media">
                            <img src={item.image} alt={item.title} loading="lazy" />
                            <div className="wb-inspiration-overlay" aria-hidden="true" />
                            <button
                                type="button"
                                className="wb-inspiration-cta"
                                onClick={(event) => {
                                    event.stopPropagation();
                                    onUseInspiration?.(item.prompt, item.title);
                                }}
                            >
                                <Sparkles className="size-3.5" aria-hidden="true" />
                                <span>做同款</span>
                                <ArrowUpRight className="size-3.5" aria-hidden="true" />
                            </button>
                        </div>
                        <div className="wb-inspiration-meta">
                            <strong>{item.title}</strong>
                            <span>{item.description || item.prompt}</span>
                        </div>
                    </article>
                ))}
            </div>
        </div>
    );
}

export function WorkbenchGallery({
    kind,
    batches,
    loading,
    filter,
    query,
    busyTaskIds,
    actions,
    historyCapped,
    modelCount,
    onFilterChange,
    onQueryChange,
    onRefresh,
    onOpenLibrary,
    onUseInspiration,
}: {
    kind: WorkbenchKind;
    batches: GalleryBatch[];
    loading: boolean;
    filter: GalleryFilter;
    query: string;
    busyTaskIds: ReadonlySet<string>;
    actions: GalleryActions;
    quickTools: WorkbenchTool[];
    historyCapped: boolean;
    modelCount?: number;
    onFilterChange: (filter: GalleryFilter) => void;
    onQueryChange: (query: string) => void;
    onRefresh: () => void;
    onOpenLibrary: () => void;
    onChooseTool: (tool: WorkbenchTool) => void;
    onUseInspiration?: (prompt: string, title?: string) => void;
}) {
    const [manualView, setManualView] = useState<"works" | "inspirations" | null>(null);
    const prevBatchCountRef = useRef(batches.length);
    useEffect(() => {
        if (batches.length > prevBatchCountRef.current) {
            setManualView("works");
        }
        prevBatchCountRef.current = batches.length;
    }, [batches.length]);

    const activeView: "works" | "inspirations" = manualView ?? (batches.length > 0 ? "works" : "inspirations");
    const visible = batches.filter((batch) => galleryBatchMatches(batch, filter, query));
    // 筛选计数按批次统计，与筛选结果一致；生成中的作品数单独按张 / 条显示。
    const totals = batches.reduce(
        (sum, batch) => ({
            outputs: sum.outputs + batch.outputs.length,
            generating: sum.generating + batch.counts.active,
            activeBatches: sum.activeBatches + (galleryBatchMatches(batch, "active", "") ? 1 : 0),
            failedBatches: sum.failedBatches + (galleryBatchMatches(batch, "failed", "") ? 1 : 0),
        }),
        { outputs: 0, generating: 0, activeBatches: 0, failedBatches: 0 },
    );
    const unit = kind === "image" ? "张" : "条";
    return (
        <section className="wb-gallery" aria-label={activeView === "inspirations" ? "灵感广场" : "我的作品"}>
            <header className="wb-gallery-head">
                <div className="wb-gallery-title">
                    <SegmentedControl<"inspirations" | "works">
                        size="sm"
                        ariaLabel="切换视图"
                        value={activeView}
                        onChange={setManualView}
                        options={[
                            { value: "inspirations", label: "灵感广场 · 做同款" },
                            { value: "works", label: totals.outputs > 0 ? `我的作品 ${totals.outputs}` : "我的作品" },
                        ]}
                    />
                    {totals.generating > 0 ? (
                        <span className="wb-gallery-live-pill">
                            {totals.generating} {unit}生成中
                        </span>
                    ) : null}
                </div>
                <div className="wb-gallery-tools">
                    {activeView === "works" ? (
                        <>
                            <SegmentedControl<GalleryFilter>
                                size="sm"
                                ariaLabel="按状态筛选"
                                value={filter}
                                onChange={onFilterChange}
                                options={[
                                    { value: "all", label: "全部" },
                                    { value: "active", label: totals.activeBatches ? `进行中 ${totals.activeBatches}` : "进行中" },
                                    { value: "done", label: "已完成" },
                                    { value: "failed", label: totals.failedBatches ? `失败 ${totals.failedBatches}` : "失败" },
                                ]}
                            />
                            <div className="relative flex items-center">
                                <Search className="pointer-events-none absolute left-2.5 size-3.5 text-[var(--user-ink-soft)]" aria-hidden="true" />
                                <ShadcnInput className="wb-gallery-search h-8 pl-8 pr-7 text-xs" placeholder="搜索提示词或场景" aria-label="搜索作品" value={query} onChange={(event) => onQueryChange(event.target.value)} />
                                {query ? (
                                    <button type="button" aria-label="清空搜索" onClick={() => onQueryChange("")} className="absolute right-2 grid size-4 place-items-center rounded text-[var(--user-ink-soft)] hover:text-[var(--user-ink)] cursor-pointer">
                                        <X className="size-3" />
                                    </button>
                                ) : null}
                            </div>
                        </>
                    ) : null}
                    <ShadcnSimpleTooltip title="刷新">
                        <button type="button" className="wb-icon-button" data-icon-only aria-label="刷新作品列表" onClick={onRefresh}>
                            <RefreshCw />
                        </button>
                    </ShadcnSimpleTooltip>
                </div>
            </header>
            <div className="wb-gallery-scroll">
                {activeView === "inspirations" ? (
                    <StudioInspirationShowcase kind={kind} modelCount={modelCount} onUseInspiration={onUseInspiration} onOpenLibrary={onOpenLibrary} />
                ) : loading && !batches.length ? (
                    <div className="wb-gallery-skeleton" aria-busy="true" aria-label="正在加载作品">
                        {Array.from({ length: 2 }, (_, index) => (
                            <div key={index} className="wb-batch is-skeleton">
                                <span className="wb-skeleton-line is-short" />
                                <span className="wb-skeleton-line" />
                                <div className="wb-tiles" style={{ "--wb-tile-ratio": "1", "--wb-tile-min": "200px" } as CSSProperties}>
                                    {Array.from({ length: 4 }, (_, tile) => (
                                        <div key={tile} className="wb-tile is-active">
                                            <span className="wb-tile-shimmer" aria-hidden />
                                        </div>
                                    ))}
                                </div>
                            </div>
                        ))}
                    </div>
                ) : !batches.length ? (
                    <StudioInspirationShowcase kind={kind} modelCount={modelCount} onUseInspiration={onUseInspiration} onOpenLibrary={onOpenLibrary} />
                ) : !visible.length ? (
                    <WorkspaceNoResultsState
                        compact
                        query={query}
                        title={query.trim() ? undefined : "这个筛选下还没有作品"}
                        description={query.trim() ? undefined : "切换到“全部”查看所有批次。"}
                        onClear={() => {
                            onQueryChange("");
                            onFilterChange("all");
                        }}
                    />
                ) : (
                    <div className="wb-batch-list">
                        {visible.map((batch) => (
                            <BatchCard key={batch.key} batch={batch} kind={kind} actions={actions} busyTaskIds={busyTaskIds} />
                        ))}
                        {historyCapped ? <p className="wb-gallery-end">这里显示最近 100 个任务，更早的记录可在任务中心查看。</p> : null}
                    </div>
                )}
            </div>
        </section>
    );
}
