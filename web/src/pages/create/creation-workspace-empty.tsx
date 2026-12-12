// 创作页空态：横幅、推荐提示词与精选作品。

import { selectAppearanceAgentName, useAppearanceStore } from "@/stores/use-appearance-store";
import type { CreationMode } from "./creation-assets";
import { ArrowRight, ArrowUp, ChevronDown, Clapperboard, FileText, Image as ImageIcon, Blocks, Bookmark, FolderOpen, Plus, Plug, Sparkles } from "lucide-react";
import { useReducedMotion } from "motion/react";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "react-router";
import { ProjectPreview } from "@/components/canvas/canvas-project-card";
import { RelativeTime } from "@/components/ui/product/relative-time";
import { ShadcnButton, ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger } from "@/components/ui/shadcn";
import { curatedInspirations, inspirationSourceOf, inspirationSources } from "@/lib/inspirations/catalog";
import { useSkillLibraryAccess } from "@/lib/skill-access";
import { workspacePath } from "@/lib/workspace-routes";
import { useUserStore } from "@/stores/use-user-store";
import { modeLabels } from "./creation-types";
import { useRecentCanvases } from "./creation-recent-canvases";
import { useTranslation } from "react-i18next";
import { translate } from "@/i18n";

export const creationEmptyBannerFrames = [
    {
        src: "/short-drama-styles/cyberpunk-neon.jpg",
        get caption() {
            return translate("create.empty.frameNeon");
        },
    },
    {
        src: "/short-drama-styles/suspense-noir.jpg",
        get caption() {
            return translate("create.empty.frameAlley");
        },
    },
    {
        src: "/short-drama-styles/retro-hong-kong.jpg",
        get caption() {
            return translate("create.empty.frameRooftop");
        },
    },
];

export function CreationEmptyBanner() {
    const { t } = useTranslation();
    const brandName = useAppearanceStore((state) => state.appearance.brandName);
    return (
        <div className="creation-empty-art" aria-hidden="true">
            {creationEmptyBannerFrames.map((frame, index) => (
                <figure key={frame.caption} className={`creation-empty-art-frame ${index === 1 ? "is-main" : index === 0 ? "is-back" : "is-front"}`}>
                    <img src={frame.src} alt="" />
                    <span>{frame.caption}</span>
                </figure>
            ))}
            <span className="creation-empty-art-caption">
                <span>{brandName}</span>
                {t("create.empty.bannerTagline")}
            </span>
        </div>
    );
}

export const creationEmptySuggestions: Array<{ mode: CreationMode; icon: typeof Clapperboard; title: string; hint: string; prompt: string; openLibrary?: boolean }> = [
    {
        mode: "video",
        icon: Clapperboard,
        get title() {
            return translate("create.empty.suggest.firstShotTitle");
        },
        get hint() {
            return translate("create.empty.suggest.firstShotHint");
        },
        prompt: "雨夜天台，镜头缓缓推近霓虹灯牌下的主角，她回眸看向镜头，强对比电影感布光",
    },
    {
        mode: "image",
        icon: ImageIcon,
        get title() {
            return translate("create.empty.suggest.referenceTitle");
        },
        get hint() {
            return translate("create.empty.suggest.referenceHint");
        },
        prompt: "",
        openLibrary: true,
    },
    {
        mode: "text",
        icon: FileText,
        get title() {
            return translate("create.empty.suggest.storyTitle");
        },
        get hint() {
            return translate("create.empty.suggest.storyHint");
        },
        prompt: "帮我续写一个短剧故事，先聊聊剧情走向：",
    },
    {
        mode: "video",
        icon: Blocks,
        get title() {
            return translate("create.empty.suggest.skillTitle");
        },
        get hint() {
            return translate("create.empty.suggest.skillHint");
        },
        prompt: "调用分镜技能，帮我规划这个镜头的拍摄方案：",
    },
];

type BentoSpotlightSlide = {
    id: string;
    tag: string;
    title: string;
    desc: string;
    cover: string;
    to: string;
};

const BENTO_SKILLS: Array<{ title: string; mode: CreationMode; cover: string; prompt: string }> = [
    {
        title: "人物三视图",
        mode: "image",
        cover: "/skill-covers/character-choice.webp",
        prompt: "生成角色三视图（正、侧、背同尺度全身设定与头肩特写），人物身份特征保持一致：",
    },
    {
        title: "分镜九宫格",
        mode: "image",
        cover: "/skill-covers/shot-board.webp",
        prompt: "生成同一场景的多机位分镜九宫格，冻结动作只改变镜头方位、高度和景别：",
    },
    {
        title: "商品卖点",
        mode: "image",
        cover: "/skill-covers/product-opening.webp",
        prompt: "围绕商品核心卖点设计高质感主图套系与光影氛围：",
    },
    {
        title: "短剧叙事",
        mode: "text",
        cover: "/skill-covers/series-pitch.webp",
        prompt: "帮我策划一个短剧故事大纲并拆分第 1 集的分场与核心冲突：",
    },
    {
        title: "AI 音乐配乐",
        mode: "audio",
        cover: "/skill-covers/dialogue-tracks.webp",
        prompt: "创作一段史诗电影感管弦与钢琴融合配乐，前奏安静克制，中段温暖渐强，适合短剧高潮镜头：",
    },
];

export function CreationEmptySuggest({ onStartPrompt, onOpenLibrary, onRequireLogin }: { onStartPrompt: (mode: CreationMode, prompt: string) => void; onOpenLibrary: () => void; onRequireLogin?: () => void }) {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const reducedMotion = useReducedMotion();
    const features = useUserStore((state) => state.features);
    const isAdmin = useUserStore((state) => state.user?.role === "admin");
    const agentName = useAppearanceStore(selectAppearanceAgentName);
    const canUseSkills = useSkillLibraryAccess();
    const { userId, sessionHydrated, canvasHydrated, recentProjects, creating, preload, createCanvas } = useRecentCanvases(onRequireLogin || onOpenLibrary);

    const slides = useMemo<BentoSpotlightSlide[]>(() => {
        const list: BentoSpotlightSlide[] = [];
        if (features.shortDramaEnabled) {
            list.push({
                id: "drama",
                tag: "短剧制作工作台",
                title: "一站成片 · 从小说到成片",
                desc: "智能分段 · 造型锁定 · 精修画布与剪映导出",
                cover: "/short-drama-styles/space-opera.jpg",
                to: "/projects",
            });
        }
        list.push({
            id: "canvas",
            tag: "自由无限画布",
            title: "节点编排 · 视频复刻与预演",
            desc: `多模型串联 · 3D 导演台 · 姿势库与${agentName}协作`,
            cover: "/short-drama-styles/cyberpunk-neon.jpg",
            to: "/canvas",
        });
        if (features.ecommerceEnabled) {
            list.push({
                id: "ecommerce",
                tag: "电商视觉 Agent",
                title: "商品卖点 · 多平台成套出图",
                desc: "跨平台风格适配 · 主图精修与详情短片",
                cover: "/short-drama-styles/retro-hong-kong.jpg",
                to: "/ecommerce",
            });
        }
        return list;
    }, [agentName, features.ecommerceEnabled, features.shortDramaEnabled]);

    const [slideIndex, setSlideIndex] = useState(0);
    const [carouselPaused, setCarouselPaused] = useState(false);
    const activeSlide = slides[slideIndex % slides.length] || slides[0];

    useEffect(() => {
        if (reducedMotion || carouselPaused || slides.length <= 1) return;
        const timer = window.setInterval(() => {
            setSlideIndex((current) => (current + 1) % slides.length);
        }, 5600);
        return () => window.clearInterval(timer);
    }, [carouselPaused, reducedMotion, slides.length]);

    const latestCanvas = recentProjects[0];
    const [recentPopoverOpen, setRecentPopoverOpen] = useState(false);

    const studioTiles = useMemo(() => {
        const tiles: Array<{ id: string; title: string; subtitle: string; cover: string; to: string }> = [];
        if (features.shortDramaEnabled) {
            tiles.push({
                id: "projects",
                title: "短剧制作",
                subtitle: "精修画布与 3D 导演台",
                cover: "/skill-covers/continuity-board.webp",
                to: "/projects",
            });
        }
        if (features.videoWorkbenchEnabled) {
            tiles.push({
                id: "video-workbench",
                title: "视频工作台",
                subtitle: "首尾帧与参考片段生成",
                cover: "/skill-covers/prompt-timeline.webp",
                to: "/toolbox/video",
            });
        }
        if (features.imageWorkbenchEnabled) {
            tiles.push({
                id: "image-workbench",
                title: "图片工作台",
                subtitle: "预设构图与批量出图",
                cover: "/skill-covers/comparison-sheet.webp",
                to: "/toolbox/image",
            });
        }
        if (features.ecommerceEnabled) {
            tiles.push({
                id: "ecommerce",
                title: "电商 Agent",
                subtitle: "商品卖点与主图套系",
                cover: "/skill-covers/reference-frames.webp",
                to: "/ecommerce",
            });
        }
        tiles.push({
            id: "assets",
            title: "资产库",
            subtitle: "素材管理 · Eagle 与团队共享",
            cover: "/skill-covers/dialogue-tracks.webp",
            to: "/assets",
        });
        if (features.taskCenterEnabled) {
            tiles.push({
                id: "tasks",
                title: "创作历史",
                subtitle: "生成记录与任务队列",
                cover: "/skill-covers/edit-points.webp",
                to: "/tasks",
            });
        }
        return tiles.slice(0, isAdmin ? 4 : 5);
    }, [features.ecommerceEnabled, features.imageWorkbenchEnabled, features.shortDramaEnabled, features.taskCenterEnabled, features.videoWorkbenchEnabled, isAdmin]);

    const recentPopoverContent = recentProjects.length ? (
        <div className="creation-recent-popover-list">
            <div className="creation-recent-popover-head">
                <span>{t("create.recent.title")}</span>
                <Link to={workspacePath("/canvas")} onClick={() => setRecentPopoverOpen(false)}>
                    {t("create.recent.viewAll")}
                </Link>
            </div>
            {recentProjects.map((project) => (
                <Link key={project.id} to={workspacePath(`/canvas/${project.id}`)} className="creation-recent-popover-item" onPointerEnter={preload} onClick={() => setRecentPopoverOpen(false)}>
                    <span className="creation-recent-popover-thumb">
                        <ProjectPreview project={{ id: project.id, nodes: project.previewNodes }} preferLatestImage />
                    </span>
                    <span className="creation-recent-popover-copy">
                        <strong>{project.title || t("create.recent.untitledCanvas")}</strong>
                        <small>
                            {t("create.recent.nodeCount", { count: project.nodeCount })} · <RelativeTime value={project.updatedAt} />
                        </small>
                    </span>
                </Link>
            ))}
        </div>
    ) : null;

    return (
        <section className="jm-studio-tools-section space-y-5" aria-label={t("create.empty.suggestLabel")}>
            {/* 顶部快捷灵感胶囊条（紧跟创作框下方，对标即梦 AI 居中胶囊行） */}
            <div className="flex flex-wrap items-center justify-center gap-2">
                {BENTO_SKILLS.map((skill) => (
                    <button
                        key={skill.title}
                        type="button"
                        className="jm-quick-pill inline-flex items-center gap-2 rounded-full border border-[var(--jm-border)] bg-[var(--jm-surface)] px-3.5 py-1.5 text-xs font-medium text-[var(--user-ink)] transition hover:border-[var(--jm-accent-border)] hover:bg-[var(--jm-surface-elevated)] cursor-pointer"
                        onClick={() => onStartPrompt(skill.mode, skill.prompt)}
                    >
                        <img src={skill.cover} alt="" loading="lazy" className="size-4 rounded-full object-cover" />
                        <span>{skill.title}</span>
                    </button>
                ))}
                {canUseSkills ? (
                    <Link
                        to={workspacePath("/skills")}
                        className="inline-flex items-center gap-1 rounded-full border border-[var(--jm-border-strong)] bg-[var(--jm-surface-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--user-ink)] transition hover:bg-[var(--jm-surface-hover)]"
                    >
                        <span>全部创作技能</span>
                        <ArrowRight className="size-3" />
                    </Link>
                ) : null}
            </div>

            {/* 全屏宽幅即梦式创作工坊横条：左侧主推大图 + 右侧 2×4 全幅工具矩阵 */}
            <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-12">
                {/* 左侧：即梦式大视觉主推轮播卡（悬停/聚焦自动暂停，大触控区指示点） */}
                {activeSlide ? (
                    <div
                        className="jm-featured-hero-card group relative flex flex-col justify-between p-5 lg:col-span-3"
                        onMouseEnter={() => setCarouselPaused(true)}
                        onMouseLeave={() => setCarouselPaused(false)}
                        onFocus={() => setCarouselPaused(true)}
                        onBlur={() => setCarouselPaused(false)}
                    >
                        <img className="pointer-events-none absolute inset-0 size-full object-cover opacity-65 transition-transform duration-500 group-hover:scale-105" src={activeSlide.cover} alt="" aria-hidden="true" />
                        <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-[#090a0d] via-[#0d0e12]/70 to-[#0d0e12]/35" aria-hidden="true" />
                        <div className="relative z-10 flex items-center justify-between gap-2">
                            <span className="inline-flex items-center gap-1.5 rounded-md border border-white/15 bg-black/65 px-2.5 py-1 text-xs font-medium text-white backdrop-blur-sm">
                                <Sparkles className="size-3.5" aria-hidden="true" />
                                {activeSlide.tag}
                            </span>
                            {slides.length > 1 ? (
                                <div className="flex items-center" role="tablist" aria-label="特色工坊切换">
                                    {slides.map((slide, index) => {
                                        const selected = index === slideIndex % slides.length;
                                        return (
                                            <button
                                                key={slide.id}
                                                type="button"
                                                role="tab"
                                                aria-selected={selected}
                                                aria-label={slide.tag}
                                                className="inline-flex h-7 min-w-7 items-center justify-center cursor-pointer"
                                                onClick={() => setSlideIndex(index)}
                                            >
                                                <span className={`block h-1.5 rounded-full transition-all ${selected ? "w-5 bg-white" : "w-1.5 bg-white/40 hover:bg-white/75"}`} />
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : null}
                        </div>
                        <div className="relative z-10 mt-6 flex items-end justify-between gap-3">
                            <div className="min-w-0 space-y-1">
                                <h2 className="text-lg font-semibold tracking-tight text-white">{activeSlide.title}</h2>
                                <p className="line-clamp-2 text-xs text-white/85">{activeSlide.desc}</p>
                            </div>
                            <ShadcnButton variant="primary" size="pill" className="shrink-0" onClick={() => navigate(workspacePath(activeSlide.to))}>
                                <span>体验</span>
                                <ArrowRight className="size-3.5" aria-hidden="true" />
                            </ShadcnButton>
                        </div>
                    </div>
                ) : null}

                {/* 右侧：全幅 2 行多列创作工具快捷卡（哑光统一材质 + 12px 清晰副文） */}
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3 lg:col-span-9 xl:grid-cols-4">
                    <button type="button" className="jm-tool-grid-card text-left" disabled={!sessionHydrated || !canvasHydrated || creating} onClick={() => void createCanvas()} onPointerEnter={preload} onFocus={preload}>
                        <span className="flex size-12 shrink-0 items-center justify-center rounded-xl border border-[var(--jm-border-strong)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink)]">
                            <Plus className="size-5" aria-hidden="true" />
                        </span>
                        <span className="min-w-0 flex-1">
                            <strong className="block truncate text-sm font-medium text-[var(--user-ink)]">{creating ? t("create.recent.creating") : "新建自由画布"}</strong>
                            <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">{t("create.recent.fromBlank")}</span>
                        </span>
                    </button>

                    {latestCanvas ? (
                        <ShadcnPopover open={recentPopoverOpen} onOpenChange={setRecentPopoverOpen}>
                            <ShadcnPopoverTrigger asChild>
                                <Link to={workspacePath(`/canvas/${latestCanvas.id}`)} className="jm-tool-grid-card" onPointerEnter={preload} onFocus={preload} title={latestCanvas.title}>
                                    <span className="size-12 shrink-0 overflow-hidden rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)]">
                                        <ProjectPreview project={{ id: latestCanvas.id, nodes: latestCanvas.previewNodes }} preferLatestImage />
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <strong className="block truncate text-sm font-medium text-[var(--user-ink)]">{latestCanvas.title || t("create.recent.untitledCanvas")}</strong>
                                        <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">
                                            {t("create.recent.nodeCount", { count: latestCanvas.nodeCount })} · <RelativeTime value={latestCanvas.updatedAt} />
                                        </span>
                                    </span>
                                </Link>
                            </ShadcnPopoverTrigger>
                            {recentPopoverContent ? (
                                <ShadcnPopoverContent align="start" className="w-80 p-2">
                                    {recentPopoverContent}
                                </ShadcnPopoverContent>
                            ) : null}
                        </ShadcnPopover>
                    ) : (
                        <button type="button" className="jm-tool-grid-card text-left" onClick={() => (userId ? navigate(workspacePath("/canvas")) : onRequireLogin?.())} onPointerEnter={preload}>
                            <span className="flex size-12 shrink-0 items-center justify-center rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink)]">
                                <FolderOpen className="size-5" aria-hidden="true" />
                            </span>
                            <span className="min-w-0 flex-1">
                                <strong className="block truncate text-sm font-medium text-[var(--user-ink)]">{t("create.recent.title")}</strong>
                                <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">{userId ? "查看画布库" : "登录后同步云端画布"}</span>
                            </span>
                        </button>
                    )}

                    {studioTiles.map((tile) => (
                        <Link key={tile.id} to={workspacePath(tile.to)} className="jm-tool-grid-card">
                            <span className="size-12 shrink-0 overflow-hidden rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)]">
                                <img src={tile.cover} alt="" loading="lazy" className="size-full object-cover" />
                            </span>
                            <span className="min-w-0 flex-1">
                                <strong className="flex items-center gap-1.5 truncate text-sm font-medium text-[var(--user-ink)]">
                                    <span className="truncate">{tile.title}</span>
                                    {tile.id === "projects" ? (
                                        <span className="jm-nav-pill" data-tone="new">
                                            New
                                        </span>
                                    ) : null}
                                </strong>
                                <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">{tile.subtitle}</span>
                            </span>
                        </Link>
                    ))}

                    <Link to={workspacePath("/mcp")} className="jm-tool-grid-card">
                        <span className="flex size-12 shrink-0 items-center justify-center rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink)]">
                            <Plug className="size-5" aria-hidden="true" />
                        </span>
                        <span className="min-w-0 flex-1">
                            <strong className="block truncate text-sm font-medium text-[var(--user-ink)]">智能体 MCP</strong>
                            <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">外部 AI 接入生图/短剧</span>
                        </span>
                    </Link>

                    {isAdmin ? (
                        <Link to={workspacePath("/plugins")} className="jm-tool-grid-card">
                            <span className="flex size-12 shrink-0 items-center justify-center rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink)]">
                                <Blocks className="size-5" aria-hidden="true" />
                            </span>
                            <span className="min-w-0 flex-1">
                                <strong className="block truncate text-sm font-medium text-[var(--user-ink)]">插件与扩展</strong>
                                <span className="mt-0.5 block truncate text-xs text-[var(--user-ink-muted)]">工作流插件与协议生态</span>
                            </span>
                        </Link>
                    ) : null}
                </div>
            </div>
        </section>
    );
}

export function CreationFeaturedWorks({ onStartPrompt }: { onStartPrompt: (mode: CreationMode, prompt: string) => void }) {
    const { t } = useTranslation();
    const [filter, setFilter] = useState<"all" | CreationMode>("all");
    const [limit, setLimit] = useState(12);
    const filtered = curatedInspirations.filter((item) => filter === "all" || item.mode === filter);
    // 只列出真正用到的外部来源；原创条目不写来源声明。
    const declaredSources = Array.from(new Set(curatedInspirations.map((item) => item.sourceId ?? "original")))
        .map((id) => inspirationSources[id])
        .filter((source) => source.notice);
    return (
        <section className="creation-featured-works" aria-labelledby="creation-featured-title">
            <div className="creation-featured-heading">
                <div>
                    <h2 id="creation-featured-title">{t("create.empty.featuredTitle")}</h2>
                </div>
                <p>{t("create.empty.featuredSummary", { count: curatedInspirations.length })}</p>
            </div>
            <div className="creation-inspiration-filters" role="group" aria-label={t("create.empty.filterLabel")}>
                {(["all", "video", "image", "text"] as const).map((value) => (
                    <button
                        key={value}
                        type="button"
                        aria-pressed={filter === value}
                        onClick={() => {
                            setFilter(value);
                            setLimit(12);
                        }}
                    >
                        {value === "all" ? t("create.empty.allInspirations") : modeLabels[value]}
                        <span>{curatedInspirations.filter((item) => value === "all" || item.mode === value).length}</span>
                    </button>
                ))}
            </div>
            <div className="creation-featured-layout">
                {filtered.slice(0, limit).map((item, index) => (
                    <button key={item.title} type="button" className={`product-collection-card creation-featured-card ${index === 0 ? "is-featured-hero" : ""}`} onClick={() => onStartPrompt(item.mode, item.prompt)}>
                        <span className="creation-featured-media">
                            <img src={item.image} alt="" loading="lazy" />
                            <span className="creation-inspiration-overlay">
                                <ArrowUp />
                                {t("create.inspiration.useIdea")}
                            </span>
                        </span>
                        <span className="creation-featured-copy">
                            <strong>{item.title}</strong>
                            <span>{item.description}</span>
                            <em>
                                <Bookmark />
                                {inspirationSourceOf(item).label} · {modeLabels[item.mode]}
                            </em>
                        </span>
                    </button>
                ))}
            </div>
            <footer className="creation-inspiration-footer">
                {limit < filtered.length ? (
                    <ShadcnButton variant="outline" size="pill" onClick={() => setLimit((count) => count + 12)}>
                        {t("create.empty.showMore")}
                        <ChevronDown className="size-3.5" />
                    </ShadcnButton>
                ) : (
                    <span>{t("create.empty.allShown", { count: filtered.length })}</span>
                )}
                <details>
                    <summary>{t("create.empty.sourcesSummary")}</summary>
                    {declaredSources.map((source) => (
                        <div key={source.name ?? source.label}>
                            <p>{source.notice}</p>
                            {source.repository ? (
                                <a href={source.repository} target="_blank" rel="noreferrer">
                                    {source.name} · {source.license}
                                </a>
                            ) : null}
                        </div>
                    ))}
                </details>
            </footer>
        </section>
    );
}
