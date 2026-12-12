import { ChevronRight, ChevronsUpDown, CircleUserRound, Clock3, Grid2x2, ImagePlay, PanelLeftClose, PanelLeftOpen, Plug, Store, UsersRound, Video, Wallet } from "lucide-react";
import { LayoutGroup, motion, useReducedMotion } from "motion/react";
import { useEffect, useMemo, useRef, useState, type ComponentType, type CSSProperties } from "react";
import { Link, useLocation, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

import { ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger } from "@/components/ui/shadcn";

import { AuthLoginLink } from "@/components/auth/auth-login-link";
import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { UserAvatar } from "@/components/layout/user-avatar";
import { UserGroupAvatarRing } from "@/components/layout/user-group-badge";
import { Kbd } from "@/components/ui/base/kbd";
import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { useWorkspaceLogout } from "@/hooks/use-workspace-logout";
import { aceternityMotion } from "@/lib/aceternity-motion";
import { cn } from "@/lib/utils";
import { preloadWorkspaceRoute } from "@/lib/workspace-route-modules";
import { useUserStore, type FeatureAvailability } from "@/stores/use-user-store";
import { useSkillLibraryAccess } from "@/lib/skill-access";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { WorkspaceAccountCard } from "./workspace-account-card";
import { WorkspaceSidebarCheckin } from "./workspace-sidebar-checkin";
import { WorkspaceSidebarStorageMeter } from "./workspace-sidebar-storage-meter";
import { openWorkspaceWallet } from "@/lib/workspace-wallet";
import { trackSiteTrafficAction } from "@/services/site-traffic";
import { WorkspaceSidebarHistory } from "./workspace-sidebar-history";
import { TeamSpaceSwitcher } from "./team-space-switcher";
import { teamIdFromPath } from "@/lib/team-query-keys";
import "./workspace-sidebar-history.css";

export type WorkspaceNavItem = {
    id: string;
    title: string;
    collapsedTitle?: string;
    icon?: ComponentType<{ className?: string; strokeWidth?: number }>;
    to?: string;
    shortcut?: string;
    badge?: string | number;
    badgeTone?: "hot" | "new" | "beta";
    action?: "search" | "logout";
    children?: WorkspaceNavItem[];
};

type WorkspaceNavGroup = {
    heading?: string;
    items: WorkspaceNavItem[];
};

// 收起侧栏时只显示短名称。
const COLLAPSED_TITLE_KEYS: Record<string, string> = {
    home: "nav.collapsed.home",
    projects: "nav.collapsed.projects",
    canvas: "nav.collapsed.canvas",
    assets: "nav.collapsed.assets",
    skills: "nav.collapsed.skills",
    plugins: "nav.collapsed.plugins",
    tasks: "nav.collapsed.tasks",
};

function toolItem(slug: NavigationToolSlug, to: string, t: TFunction): WorkspaceNavItem {
    const tool = navigationTools.find((item) => item.slug === slug);
    return { id: slug, title: tool ? t(tool.labelKey) : slug, icon: tool?.icon, to };
}

function buildNav(features: FeatureAvailability, t: TFunction, canUseSkills: boolean, isAdmin: boolean): { groups: WorkspaceNavGroup[]; footer: WorkspaceNavItem[] } {
    // 1:1 对标即梦 AI 左侧导航栏：纯黑哑光底色 + 精致极简纯白/银灰线性图标 + 极细横杆分区 + 克制 Hot/New/Beta 小胶囊；
    // 普通用户隐藏偏底层协议配置的「插件」入口，仅管理员可见。
    const groups: WorkspaceNavGroup[] = [
        {
            items: [
                { ...toolItem("create", "/", t), id: "home", title: t("nav.sidebar.home"), collapsedTitle: "创作" },
                ...(features.imageWorkbenchEnabled ? [{ id: "toolbox-image", title: t("nav.sidebar.toolboxImage"), collapsedTitle: "图片", icon: ImagePlay, to: "/toolbox/image" }] : []),
                ...(features.videoWorkbenchEnabled ? [{ id: "toolbox-video", title: t("nav.sidebar.toolboxVideo"), collapsedTitle: "视频", icon: Video, to: "/toolbox/video" }] : []),
                { ...toolItem("canvas", "/canvas", t), title: t("nav.sidebar.canvas"), collapsedTitle: "画布", badge: "Hot", badgeTone: "hot" as const },
                { ...toolItem("assets", "/assets", t), title: t("nav.sidebar.assets"), collapsedTitle: "资产" },
            ],
        },
        {
            heading: t("nav.sidebar.headingTools"),
            items: [
                ...(features.shortDramaEnabled ? [{ ...toolItem("projects", "/projects", t), title: t("nav.sidebar.projects"), collapsedTitle: "短剧", badge: "New", badgeTone: "new" as const }] : []),
                ...(features.ecommerceEnabled ? [{ id: "ecommerce", title: t("nav.sidebar.ecommerce"), collapsedTitle: "电商", icon: Store, to: "/ecommerce" }] : []),
                ...(canUseSkills ? [{ ...toolItem("skills", "/skills", t), title: t("nav.sidebar.skills"), collapsedTitle: "技能" }] : []),
                ...(isAdmin && features.pluginCenterEnabled ? [{ ...toolItem("plugins", "/plugins", t), title: t("nav.sidebar.plugins"), collapsedTitle: "插件" }] : []),
                { id: "mcp", title: "智能体 MCP", collapsedTitle: "MCP", icon: Plug, to: "/mcp", badge: "Beta", badgeTone: "beta" as const },
                ...(features.taskCenterEnabled ? [{ id: "tasks", title: t("nav.sidebar.history"), collapsedTitle: "历史", icon: Clock3, to: "/tasks" }] : []),
                ...(features.teamsEnabled ? [{ id: "teams", title: "公司与团队", collapsedTitle: "团队", icon: UsersRound, to: "/teams" }] : []),
            ],
        },
    ];

    return { groups, footer: [] };
}

function WorkspaceSidebarProfile({ collapsed, user }: { collapsed: boolean; user: NonNullable<ReturnType<typeof useUserStore.getState>["user"]> | null }) {
    const [menuOpen, setMenuOpen] = useState(false);
    const { t } = useTranslation();
    const profileName = user?.displayName || user?.username || t("shell.guest");
    const profileMeta = user?.email || (user ? `@${user.username}` : "");
    const teamId = teamIdFromPath(useLocation().pathname);

    if (!user) {
        return (
            <AuthLoginLink className={cn("app-workspace-sidebar-profile", collapsed && "is-collapsed")} aria-label={t("shell.login")} title={t("shell.login")}>
                <span className="app-workspace-sidebar-profile-avatar">
                    <CircleUserRound aria-hidden />
                </span>
                {!collapsed ? <span>{t("shell.guest")}</span> : null}
            </AuthLoginLink>
        );
    }

    const content = (
        <WorkspaceAccountCard
            onNavigate={() => setMenuOpen(false)}
            onWallet={() => {
                setMenuOpen(false);
                openWorkspaceWallet();
            }}
        />
    );

    return (
        <div className={cn("app-workspace-sidebar-account", collapsed && "is-collapsed")}>
            {!teamId ? <WorkspaceSidebarCheckin collapsed={collapsed} /> : null}
            {!teamId ? <WorkspaceSidebarStorageMeter collapsed={collapsed} /> : null}
            <div className={cn("app-workspace-sidebar-profile-row", collapsed && "is-collapsed")}>
                <ShadcnPopover open={menuOpen} onOpenChange={setMenuOpen}>
                    <ShadcnPopoverTrigger asChild>
                        <button type="button" className={cn("app-workspace-sidebar-profile", collapsed && "is-collapsed")} aria-label={t("shell.openAccountMenu")} title={profileName}>
                            <UserGroupAvatarRing>
                                <UserAvatar user={user} className="app-workspace-sidebar-profile-avatar" />
                            </UserGroupAvatarRing>
                            {!collapsed ? (
                                <span className="app-workspace-sidebar-profile-copy">
                                    <strong>{profileName}</strong>
                                    <span>{profileMeta}</span>
                                </span>
                            ) : null}
                            {!collapsed ? <ChevronsUpDown className="app-workspace-sidebar-profile-toggle" aria-hidden /> : null}
                        </button>
                    </ShadcnPopoverTrigger>
                    <ShadcnPopoverContent side={collapsed ? "right" : "top"} align="end" sideOffset={10} className="workspace-account-popover w-72 p-1.5">
                        {content}
                    </ShadcnPopoverContent>
                </ShadcnPopover>
            </div>
        </div>
    );
}

function WorkspaceSwitcher({ collapsed, onNavigate, onExpand, onCollapse }: { collapsed: boolean; onNavigate: () => void; onExpand: () => void; onCollapse: () => void }) {
    const appearance = useAppearanceStore((state) => state.appearance);
    const { t } = useTranslation();
    const user = useUserStore((state) => state.user);
    const teamsEnabled = useUserStore((state) => state.features.teamsEnabled);
    // 未上传自定义 Logo 时用内置取景框字形（与欢迎页、登录框、加载页同一个 /logo.svg），放在墨色实底方块里；
    // 自定义 Logo 的配色不可预知，改用中性浅底方块承托。
    const mark = (
        <BrandLogoFrame
            className={cn("app-workspace-brand-mark grid shrink-0 place-items-center", !appearance.logoConfigured && "is-builtin")}
            logoClassName="size-5 object-contain"
            alt=""
            fallback={<span className="app-workspace-brand-glyph" aria-hidden />}
        />
    );
    return (
        <div className={cn("jm-sidebar-header shrink-0", collapsed && "is-collapsed")}>
            <div className={cn("app-workspace-sidebar-brand-row relative shrink-0", collapsed && "is-collapsed")}>
                <Link to="/" onClick={onNavigate} className="app-workspace-sidebar-brand-button group" aria-label={t("shell.brandHome", { brand: appearance.brandName })}>
                    {mark}
                    {!collapsed ? <span className="app-workspace-brand-wordmark truncate">{appearance.brandName}</span> : null}
                </Link>
                <button
                    type="button"
                    className="product-icon-button app-workspace-brand-toggle"
                    aria-label={t(collapsed ? "shell.expandSidebarMenu" : "shell.collapseSidebar")}
                    title={t(collapsed ? "shell.expandSidebarMenu" : "shell.collapseSidebar")}
                    onClick={collapsed ? onExpand : onCollapse}
                >
                    {collapsed ? <PanelLeftOpen className="size-4" strokeWidth={1.65} aria-hidden /> : <PanelLeftClose className="size-4" strokeWidth={1.65} aria-hidden />}
                </button>
            </div>
            {user && teamsEnabled && !collapsed ? (
                <div className="jm-space-switcher-wrap">
                    <TeamSpaceSwitcher collapsed={false} onNavigate={onNavigate} />
                </div>
            ) : null}
        </div>
    );
}

function NavItem({
    item,
    activeId,
    onSelect,
    onOpenSearch,
    onLogout,
    level = 0,
    collapsed = false,
}: {
    item: WorkspaceNavItem;
    activeId: string;
    onSelect: (id: string) => void;
    onOpenSearch: () => void;
    onLogout: () => void;
    level?: number;
    collapsed?: boolean;
}) {
    const { t } = useTranslation();
    const isActive = activeId === item.id || (item.id === "settings" && activeId.startsWith("settings:"));
    const hasChildren = Boolean(item.children?.length);
    const [isOpen, setIsOpen] = useState(false);
    const reducedMotion = useReducedMotion();

    // 激活分支自动展开（如设置分区子项），保证当前位置可见。
    useEffect(() => {
        if (isActive && hasChildren) setIsOpen(true);
    }, [isActive, hasChildren]);

    const Icon = item.icon;
    const rowStyle = !collapsed && level ? ({ paddingLeft: `${level * 12 + 8}px` } as CSSProperties) : undefined;

    const collapsedTitle = item.collapsedTitle ?? (COLLAPSED_TITLE_KEYS[item.id] ? t(COLLAPSED_TITLE_KEYS[item.id]) : item.title.slice(0, 2));
    const rowContent = (
        <>
            <span className="app-workspace-nav-main flex min-w-0 items-center gap-3">
                {Icon ? (
                    <span className="app-workspace-nav-icon jm-nav-icon" data-nav-icon={item.id} aria-hidden>
                        <Icon className="size-[17px] shrink-0" strokeWidth={1.75} />
                    </span>
                ) : (
                    <span className="size-1.5 shrink-0 rounded-full bg-current opacity-60" aria-hidden />
                )}
                <span className="app-workspace-nav-title truncate">{collapsed ? collapsedTitle : item.title}</span>
            </span>
            <span className="app-workspace-nav-meta flex shrink-0 items-center gap-2">
                {item.shortcut ? <Kbd className="hidden group-hover:inline-flex">{item.shortcut}</Kbd> : null}
                {item.badge !== undefined ? (
                    <span className="jm-nav-pill" data-tone={item.badgeTone ?? "new"}>
                        {item.badge}
                    </span>
                ) : null}
                {hasChildren ? <ChevronRight className={cn("size-3.5 shrink-0 text-[var(--user-ink-muted)] transition-transform duration-200", isOpen && "rotate-90")} strokeWidth={2} /> : null}
            </span>
        </>
    );

    const rowClassName = cn(
        "app-workspace-nav-link jm-nav-link group relative isolate flex min-h-10 w-full items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-sm transition-[background-color,color] duration-150 select-none",
        collapsed && "is-collapsed",
        isActive ? "is-active font-medium" : "font-normal",
    );
    const activePill = isActive ? <motion.span layoutId="workspace-nav-active-pill" className="app-workspace-nav-active-pill" aria-hidden transition={reducedMotion ? { duration: 0 } : aceternityMotion.spring.dock} /> : null;

    const handleClick = () => {
        if (item.action === "search") {
            onOpenSearch();
            return;
        }
        if (item.action === "logout") {
            onLogout();
            return;
        }
        if (hasChildren) {
            setIsOpen((open) => !open);
            return;
        }
        if (item.to === "/" || item.to === "/create") trackSiteTrafficAction("open_create");
        if (item.to === "/ecommerce") trackSiteTrafficAction("open_ecommerce");
        onSelect(item.id);
    };

    // 局部 const：闭包内 TS 保留窄化，供 preload 回调使用。
    const linkTo = item.to;

    return (
        <div className="flex w-full flex-col">
            {linkTo ? (
                <Link
                    to={linkTo}
                    viewTransition
                    aria-current={isActive ? "page" : undefined}
                    className={rowClassName}
                    data-nav-id={item.id}
                    style={rowStyle}
                    aria-label={collapsed ? item.title : undefined}
                    title={collapsed ? item.title : undefined}
                    onClick={handleClick}
                    onFocus={() => preloadWorkspaceRoute(linkTo)}
                    onPointerDown={() => preloadWorkspaceRoute(linkTo)}
                    onPointerEnter={() => preloadWorkspaceRoute(linkTo)}
                >
                    {activePill}
                    {rowContent}
                </Link>
            ) : (
                <button
                    type="button"
                    className={rowClassName}
                    data-nav-id={item.id}
                    style={rowStyle}
                    aria-label={collapsed ? item.title : undefined}
                    title={collapsed ? item.title : undefined}
                    onClick={handleClick}
                    aria-expanded={hasChildren ? isOpen : undefined}
                >
                    {activePill}
                    {rowContent}
                </button>
            )}

            {hasChildren && !collapsed ? (
                <div className={cn("grid transition-[grid-template-rows,opacity] duration-200 ease-in-out", isOpen ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0")}>
                    <div className="relative flex min-h-0 flex-col gap-0.5 overflow-hidden pt-0.5">
                        {item.children!.map((child) => (
                            <NavItem key={child.id} item={child} activeId={activeId} onSelect={onSelect} onOpenSearch={onOpenSearch} onLogout={onLogout} level={level + 1} collapsed={false} />
                        ))}
                    </div>
                </div>
            ) : null}
        </div>
    );
}

function NavGroup({
    group,
    groupIndex,
    activeId,
    onNavigate,
    onOpenSearch,
    onLogout,
    collapsed,
}: {
    group: WorkspaceNavGroup;
    groupIndex: number;
    activeId: string;
    onNavigate: () => void;
    onOpenSearch: () => void;
    onLogout: () => void;
    collapsed: boolean;
}) {
    const hasActive = group.items.some((item) => item.id === activeId || (item.id === "settings" && activeId.startsWith("settings:")));

    const content = (
        <div className="flex flex-col gap-1">
            {group.items.map((item) => (
                <NavItem key={item.id} item={item} activeId={activeId} onSelect={onNavigate} onOpenSearch={onOpenSearch} onLogout={onLogout} collapsed={collapsed} />
            ))}
        </div>
    );

    const [toolsPopoverOpen, setToolsPopoverOpen] = useState(false);

    // 窄栏（即梦模式）下用清晰横杆分隔核心导航与「更多」扩展工具浮层。
    if (collapsed && group.heading && group.items.length > 0) {
        return (
            <div className="app-workspace-nav-group flex shrink-0 flex-col items-center" data-nav-group-heading={group.heading}>
                <div className="jm-sidebar-divider is-collapsed" role="separator" aria-hidden="true" />
                <ShadcnPopover open={toolsPopoverOpen} onOpenChange={setToolsPopoverOpen}>
                    <ShadcnPopoverTrigger asChild>
                        <button type="button" className={cn("jm-rail-item", hasActive && "is-active")} aria-label={group.heading} title={group.heading}>
                            <span className="jm-nav-icon" data-nav-icon="more" aria-hidden="true">
                                <Grid2x2 className="size-[18px] shrink-0" strokeWidth={1.9} />
                            </span>
                            <span>更多</span>
                        </button>
                    </ShadcnPopoverTrigger>
                    <ShadcnPopoverContent side="right" align="start" sideOffset={12} className="w-60 p-2">
                        <div className="mb-1.5 px-2.5 text-xs font-medium text-[var(--user-ink-muted)]">{group.heading}</div>
                        <div className="flex flex-col gap-0.5">
                            {group.items.map((item) => {
                                const ItemIcon = item.icon;
                                const active = activeId === item.id;
                                return item.to ? (
                                    <Link
                                        key={item.id}
                                        to={item.to}
                                        className={cn("jm-rail-item-expanded", active && "is-active")}
                                        onClick={() => {
                                            setToolsPopoverOpen(false);
                                            onNavigate();
                                        }}
                                        onPointerEnter={() => preloadWorkspaceRoute(item.to!)}
                                    >
                                        {ItemIcon ? (
                                            <span className="jm-nav-icon" data-nav-icon={item.id} aria-hidden="true">
                                                <ItemIcon className="size-[18px] shrink-0" strokeWidth={1.9} />
                                            </span>
                                        ) : null}
                                        <span className="truncate">{item.title}</span>
                                        {item.badge !== undefined ? (
                                            <span className="jm-nav-pill ml-auto" data-tone={item.badgeTone ?? "new"}>
                                                {item.badge}
                                            </span>
                                        ) : null}
                                    </Link>
                                ) : null;
                            })}
                        </div>
                    </ShadcnPopoverContent>
                </ShadcnPopover>
            </div>
        );
    }

    // 展开态与无标题分组：直接以明显横杆清晰分隔分类，所有入口常驻直达、亮字体高可读。
    return (
        <div className="app-workspace-nav-group flex shrink-0 flex-col" data-nav-group-heading={group.heading || ""}>
            {groupIndex > 0 ? <div className="jm-sidebar-divider" role="separator" aria-hidden="true" /> : null}
            {content}
        </div>
    );
}

// 菜单项 id 与实际路由不一定同名：/toolbox/image 和 /toolbox/video 共用 toolbox 前缀，
// 只取首段会让两者都匹配不到任何菜单项，侧栏因此没有高亮。
export function workspaceNavActiveId(pathname: string, section?: string | null) {
    const segments = pathname.split("/").filter(Boolean);
    if (segments[0] === "toolbox" && segments[1]) return `toolbox-${segments[1]}`;
    const slug = segments[0] || "home";
    if (slug === "create") return "home";
    return slug === "settings" && section ? `settings:${section}` : slug;
}

export function WorkspaceSidebarNav({ collapsed, onNavigate, onOpenSearch, onExpand, onCollapse }: { collapsed: boolean; onNavigate: () => void; onOpenSearch: () => void; onExpand: () => void; onCollapse: () => void }) {
    const { pathname } = useLocation();
    const [searchParams] = useSearchParams();
    const features = useUserStore((state) => state.features);
    const user = useUserStore((state) => state.user);
    const { handleLogout } = useWorkspaceLogout();
    const { t, i18n } = useTranslation();
    const canUseSkills = useSkillLibraryAccess();
    const isAdmin = user?.role === "admin";
    const personalNav = useMemo(() => buildNav(features, t, canUseSkills, isAdmin), [features, t, i18n.language, canUseSkills, isAdmin]);
    const teamId = features.teamsEnabled ? teamIdFromPath(pathname) : undefined;
    const base = teamId ? `/teams/${encodeURIComponent(teamId)}` : "";
    const { groups, footer } = teamId
        ? {
              groups: [
                  {
                      items: [
                          ...personalNav.groups[0].items
                              .filter((item) => item.id === "canvas" || item.id === "assets" || (features.creditsEnabled && item.id === "home"))
                              .map((item) => ({ ...item, to: `${base}${item.id === "home" ? "/create" : item.to}` })),
                          { id: "team-members", title: "成员与邀请", icon: UsersRound, to: `${base}/members` },
                          ...(features.creditsEnabled ? [{ id: "team-wallet", title: "团队积分", icon: Wallet, to: `${base}/wallet` }] : []),
                      ],
                  },
              ],
              footer: [],
          }
        : personalNav;
    const section = pathname.slice(base.length).split("/")[1];
    const activeId = teamId && (section === "members" || section === "wallet") ? `team-${section}` : pathname === "/teams" ? "teams" : workspaceNavActiveId(pathname.slice(base.length) || "/canvas", searchParams.get("section"));

    const scrollRef = useRef<HTMLDivElement>(null);
    const sectionsRef = useRef<HTMLDivElement>(null);
    const [scrollState, setScrollState] = useState({ hasTopFade: false, hasBottomFade: false });
    const handleScroll = () => {
        const element = scrollRef.current;
        if (!element) return;
        const { scrollTop, scrollHeight, clientHeight } = element;
        const next = {
            hasTopFade: scrollTop > 0,
            hasBottomFade: scrollTop + clientHeight < scrollHeight - 1,
        };
        setScrollState((previous) => (previous.hasTopFade === next.hasTopFade && previous.hasBottomFade === next.hasBottomFade ? previous : next));
    };
    useEffect(() => {
        handleScroll();
        if (typeof ResizeObserver === "undefined") return;
        const observer = new ResizeObserver(handleScroll);
        if (scrollRef.current) observer.observe(scrollRef.current);
        if (sectionsRef.current) observer.observe(sectionsRef.current);
        return () => observer.disconnect();
    }, []);

    return (
        <div className={cn("app-workspace-sidebar-nav flex h-full shrink-0 flex-col", collapsed && "is-collapsed")}>
            <WorkspaceSwitcher collapsed={collapsed} onNavigate={onNavigate} onExpand={onExpand} onCollapse={onCollapse} />

            <LayoutGroup id="workspace-sidebar-nav">
                <div
                    ref={scrollRef}
                    onScroll={handleScroll}
                    className={cn(
                        "app-workspace-sidebar-scroll-area flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-2.5 pb-3 pt-2",
                        collapsed && "is-collapsed",
                        scrollState.hasTopFade && "has-top-fade",
                        scrollState.hasBottomFade && "has-bottom-fade",
                    )}
                >
                    <div ref={sectionsRef} className="app-workspace-sidebar-sections">
                        <nav className="app-workspace-sidebar-navigation" aria-label={t("nav.sections.create")}>
                            {groups.map((group, index) => (
                                <NavGroup key={index} group={group} groupIndex={index} activeId={activeId} onNavigate={onNavigate} onOpenSearch={onOpenSearch} onLogout={() => void handleLogout()} collapsed={collapsed} />
                            ))}
                        </nav>
                        {!collapsed && user && !teamId ? (
                            <>
                                <div className="jm-sidebar-divider" role="separator" aria-hidden="true" />
                                <WorkspaceSidebarHistory key={user.id} userId={user.id} onNavigate={onNavigate} />
                            </>
                        ) : null}
                    </div>
                </div>
            </LayoutGroup>

            <div className="app-workspace-sidebar-footer shrink-0 px-3 py-3">
                <WorkspaceSidebarProfile collapsed={collapsed} user={user} />
                {footer.length ? (
                    <div className="mt-2 flex flex-col gap-0.5">
                        {footer.map((item) => (
                            <NavItem key={item.id} item={item} activeId={activeId} onSelect={onNavigate} onOpenSearch={onOpenSearch} onLogout={() => void handleLogout()} collapsed={collapsed} />
                        ))}
                    </div>
                ) : null}
            </div>
        </div>
    );
}
