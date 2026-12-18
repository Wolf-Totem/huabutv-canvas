import { ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import {
    Activity,
    ArrowLeft,
    BarChart3,
    BellRing,
    BookMarked,
    Bot,
    ChevronDown,
    ChevronRight,
    CloudUpload,
    Coins,
    CreditCard,
    Crown,
    Database,
    FileClock,
    Gauge,
    Gift,
    HardDrive,
    Home,
    Inbox,
    Infinity as InfinityIcon,
    KeyRound,
    Layers3,
    LayoutGrid,
    LibraryBig,
    LogIn,
    Mail,
    MailSearch,
    Megaphone,
    MessageSquareText,
    MousePointerClick,
    Paintbrush,
    Palette,
    PanelLeftClose,
    PanelLeftOpen,
    PersonStanding,
    PlugZap,
    RadioTower,
    Rows3,
    Search,
    Settings2,
    Shapes,
    ShieldAlert,
    ShieldCheck,
    ShoppingBag,
    Sparkles,
    TicketCheck,
    ToggleLeft,
    UsersRound,
    Wand2,
} from "lucide-react";
import { Suspense, useEffect, useState, type ReactNode } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";

import { AppChangelogButton } from "@/components/layout/app-changelog-modal";
import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { publishWorkspaceSidebarCollapsed, readWorkspaceSidebarCollapsed, subscribeWorkspaceSidebarCollapsed } from "@/components/layout/workspace-sidebar-state";
import { AppFeedbackProvider } from "@/components/layout/app-feedback";
import { ShadcnDropdownMenu, ShadcnDropdownMenuContent, ShadcnDropdownMenuItem, ShadcnDropdownMenuSeparator, ShadcnDropdownMenuTrigger } from "@/components/ui/shadcn";
import { cn } from "@/lib/utils";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";
import { useUserStore } from "@/stores/use-user-store";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { getIsolatedAdminAntTheme } from "../theme/admin-ant-theme";
import { AdminTooltip } from "../ui/controls";
import { AdminGlobalSearch } from "./admin-global-search";
import type { AdminSearchEntry } from "../lib/navigation-search";
import { AdminDensityProvider, useAdminDensity } from "./admin-density";
import "@/styles/admin-ui.css";
import "../theme/admin-tokens.css";
import "../theme/admin-chrome.css";
import "../theme/admin-redesign.css";

type AdminNavigationItem = {
    path: string;
    label: string;
    /** 折叠侧栏图标下方的两字名称，与用户端折叠导航保持一致。 */
    shortLabel: string;
    keywords?: string;
    icon: ReactNode;
    requireFeature?: "frontendModelsEnabled";
};

type AdminNavigationSubGroup = {
    key: string;
    label: string;
    icon?: ReactNode;
    items: AdminNavigationItem[];
};

type AdminNavigationGroup = {
    key: string;
    label: string;
    icon: ReactNode;
    items: AdminNavigationItem[];
    subGroups?: AdminNavigationSubGroup[];
    direct?: boolean;
};

// 参照画布TV（MaomaoTV）管理后台的对象化清晰分类：
// 运营监控 / 用户中心 / 登录与认证 / 模型与渠道 / 支付与账务 / 内容与社区 / 创作与工具 / 插件与 MCP / 通知管理 / 存储与备份 / 系统设置 / 系统性能。
// 一个页面一个入口，默认仅展开当前所在分组，侧栏清爽无冗长堆叠。
const adminNavigation: AdminNavigationGroup[] = [
    {
        key: "overview",
        label: "运营监控",
        icon: <Activity />,
        items: [
            { path: "/admin", keywords: "统计 仪表盘 收入 使用量 dashboard analytics 运营监控", label: "运行总览", shortLabel: "总览", icon: <BarChart3 className="size-4" /> },
            { path: "/admin/traffic", keywords: "访问 访客 页面 操作 流量 traffic 运营监控", label: "访问统计", shortLabel: "访问", icon: <MousePointerClick className="size-4" /> },
            { path: "/admin/logs", keywords: "请求 日志 错误 调用 计费 退款", label: "请求明细", shortLabel: "请求", icon: <FileClock className="size-4" /> },
        ],
    },
    {
        key: "users",
        label: "用户中心",
        icon: <UsersRound />,
        items: [
            { path: "/admin/users", keywords: "账号 用户 权限 封禁 密码", label: "用户管理", shortLabel: "用户", icon: <UsersRound className="size-4" /> },
            { path: "/admin/user-groups", keywords: "用户组 倍率 VIP 定价", label: "用户分组", shortLabel: "分组", icon: <Crown className="size-4" /> },
            { path: "/admin/feedbacks", keywords: "反馈 工单 建议 问题", label: "用户反馈", shortLabel: "反馈", icon: <Inbox className="size-4" /> },
        ],
    },
    {
        key: "auth",
        label: "登录与认证",
        icon: <ShieldCheck />,
        items: [
            { path: "/admin/settings/access", keywords: "登录 注册 验证码 认证 人机验证 极验 Turnstile 微信 Linux.do 协议", label: "登录与注册", shortLabel: "注册", icon: <ShieldCheck className="size-4" /> },
            { path: "/admin/settings/sms", keywords: "短信 阿里云 腾讯云 手机号 验证码 找回密码 认证策略", label: "短信与验证码", shortLabel: "短信", icon: <KeyRound className="size-4" /> },
            { path: "/admin/settings/email", keywords: "邮件 SMTP 发信 邮箱 服务 验证码 设置", label: "邮件服务", shortLabel: "邮件", icon: <Mail className="size-4" /> },
            { path: "/admin/email-logs", keywords: "邮件 发送 记录 验证码", label: "邮件记录", shortLabel: "发信", icon: <MailSearch className="size-4" /> },
            { path: "/admin/login-logs", keywords: "登录 记录 IP 安全 审计 日志", label: "登录日志", shortLabel: "登录", icon: <LogIn className="size-4" /> },
        ],
    },
    {
        key: "models",
        label: "模型与渠道",
        icon: <RadioTower />,
        items: [
            { path: "/admin/channels", keywords: "渠道 模型 API Key 密钥 上游 定价 协议 分层生成", label: "渠道与模型", shortLabel: "渠道", icon: <RadioTower className="size-4" /> },
            { path: "/admin/request-protocols", keywords: "请求协议 接口 供应商 映射 声明式 插件 版本", label: "请求协议", shortLabel: "协议", icon: <PlugZap className="size-4" /> },
            { path: "/admin/models", keywords: "前台模型 逻辑模型 能力", label: "前台模型", shortLabel: "模型", icon: <Layers3 className="size-4" />, requireFeature: "frontendModelsEnabled" },
            { path: "/admin/settings/response-interception", keywords: "错误 提示 改写 拦截 敏感词 过滤 报错 文案 替换", label: "错误提示改写", shortLabel: "改写", icon: <ShieldAlert className="size-4" /> },
            { path: "/admin/settings/ark-private-assets", keywords: "方舟 素材库 火山 认证", label: "方舟素材库", shortLabel: "方舟", icon: <CloudUpload className="size-4" /> },
        ],
    },
    {
        key: "payments",
        label: "支付与账务",
        icon: <CreditCard />,
        items: [
            { path: "/admin/payments", keywords: "支付 充值 订单 对账 商品 支付宝 微信 汇付", label: "支付与订单", shortLabel: "支付", icon: <CreditCard className="size-4" /> },
            { path: "/admin/redemption-codes", keywords: "兑换码 发卡 联动小铺 卡密 积分 容量 会员卡", label: "兑换码与发卡", shortLabel: "兑换", icon: <TicketCheck className="size-4" /> },
            { path: "/admin/credit-operations", keywords: "积分 余额 运营 计费 核对 异常 冻结 退款", label: "积分与核对", shortLabel: "积分", icon: <Coins className="size-4" /> },
            { path: "/admin/referral", keywords: "推广 中心 邀请 佣金 返佣 明细", label: "推广中心", shortLabel: "推广", icon: <Gift className="size-4" /> },
        ],
    },
    {
        key: "content",
        label: "内容与素材",
        icon: <Shapes />,
        items: [
            { path: "/admin/discover-canvases", keywords: "发现 广场 画布 模板 复刻 一键同款", label: "发现画布管理", shortLabel: "发现", icon: <LayoutGrid className="size-4" /> },
            { path: "/admin/official-assets", keywords: "官方 素材 角色卡 预设 公共资产", label: "官方素材库", shortLabel: "素材", icon: <LibraryBig className="size-4" /> },
            { path: "/admin/official-asset-recommendations", keywords: "素材 推荐 审核 角色卡 退回 发布", label: "素材推荐审核", shortLabel: "审核", icon: <Inbox className="size-4" /> },
            { path: "/admin/pose-library", keywords: "姿势 动作 pose", label: "姿势库", shortLabel: "姿势", icon: <PersonStanding className="size-4" /> },
        ],
    },
    {
        key: "creation",
        label: "创作与工具",
        icon: <Wand2 />,
        items: [
            { path: "/admin/workbench-tools", keywords: "工作台 工具 首页", label: "工作台工具", shortLabel: "工具", icon: <Shapes className="size-4" /> },
            { path: "/admin/prompt-templates", keywords: "提示词 模板 分镜 prompt", label: "提示词模板", shortLabel: "模板", icon: <MessageSquareText className="size-4" /> },
            { path: "/admin/settings/drawing-engine", keywords: "绘图 画板 引擎 Excalidraw", label: "绘图引擎", shortLabel: "绘图", icon: <Paintbrush className="size-4" /> },
            { path: "/admin/skills", keywords: "技能 skill", label: "技能管理", shortLabel: "技能", icon: <Wand2 className="size-4" /> },
            { path: "/admin/skill-curation", keywords: "技能 分类 推荐", label: "技能分类", shortLabel: "分类", icon: <Sparkles className="size-4" /> },
            { path: "/admin/agent-lessons", keywords: "Agent 记忆 经验", label: "Agent 记忆", shortLabel: "记忆", icon: <BookMarked className="size-4" /> },
        ],
        subGroups: [
            {
                key: "ecommerce",
                label: "电商工作室",
                icon: <ShoppingBag />,
                items: [
                    { path: "/admin/ecommerce/agent", keywords: "电商 工作室 Agent 模型 配置", label: "工作室配置", shortLabel: "电商", icon: <Bot className="size-4" /> },
                    { path: "/admin/ecommerce/library", keywords: "电商 知识 技能 品类 视觉知识库", label: "知识与技能", shortLabel: "知识", icon: <Database className="size-4" /> },
                ],
            },
        ],
    },
    {
        key: "plugins",
        label: "插件与 MCP",
        icon: <PlugZap />,
        items: [
            { path: "/admin/plugins", keywords: "插件 中心 管理 支付 短信 协议 plugin", label: "插件中心", shortLabel: "插件", icon: <PlugZap className="size-4" /> },
            { path: "/admin/mcp", keywords: "MCP 工具 连接 市场 Agent", label: "MCP 管理", shortLabel: "MCP", icon: <PlugZap className="size-4" /> },
        ],
    },
    {
        key: "notifications",
        label: "通知管理",
        icon: <Megaphone />,
        items: [
            { path: "/admin/announcements", keywords: "公告 更新 弹窗 站内 通知", label: "系统公告", shortLabel: "公告", icon: <BellRing className="size-4" /> },
            { path: "/admin/banner-announcements", keywords: "常驻通知 顶部 横幅 banner", label: "顶部横幅", shortLabel: "横幅", icon: <Megaphone className="size-4" /> },
        ],
    },
    {
        key: "storage",
        label: "存储与备份",
        icon: <HardDrive />,
        items: [
            { path: "/admin/settings/storage", keywords: "存储 OSS S3 R2 对象存储 上传", label: "存储服务", shortLabel: "存储", icon: <HardDrive className="size-4" /> },
            { path: "/admin/resources", keywords: "资源 文件 素材 存储 清理 引用索引", label: "存储资源", shortLabel: "资源", icon: <Database className="size-4" /> },
            { path: "/admin/settings/database-backup", keywords: "数据库 备份 加密 定时 恢复 密钥 age", label: "数据库备份", shortLabel: "备份", icon: <Database className="size-4" /> },
        ],
    },
    {
        key: "settings",
        label: "系统设置",
        icon: <Settings2 />,
        items: [
            { path: "/admin/settings/appearance", keywords: "站点 外观 品牌 主题 Logo 皮肤 欢迎页", label: "站点及外观", shortLabel: "外观", icon: <Palette className="size-4" /> },
            { path: "/admin/settings/features", keywords: "功能 开关 开放 在线支付 发卡小铺 团队", label: "功能开放", shortLabel: "功能", icon: <ToggleLeft className="size-4" /> },
            { path: "/admin/settings/runtime-policy", keywords: "资源 策略 并发 限流 配额 worker", label: "资源与策略", shortLabel: "策略", icon: <Settings2 className="size-4" /> },
            { path: "/admin/settings/third-party", keywords: "第三方 参数 配置 密钥 LibTV", label: "第三方参数", shortLabel: "三方", icon: <KeyRound className="size-4" /> },
        ],
    },
    {
        key: "system-performance",
        label: "系统性能",
        icon: <Gauge />,
        direct: true,
        items: [{ path: "/admin/settings/system-performance", keywords: "性能 监控 CPU 内存 缓存 队列", label: "系统性能", shortLabel: "性能", icon: <Gauge className="size-4" /> }],
    },
];

function isAdminNavigationPath(pathname: string, navigationPath: string) {
    if (navigationPath === "/admin") {
        return pathname === navigationPath;
    }
    return pathname === navigationPath || pathname.startsWith(`${navigationPath}/`);
}

function findAdminNavigation(pathname: string) {
    let matched: { group: AdminNavigationGroup; subGroup?: AdminNavigationSubGroup; item: AdminNavigationItem } | undefined;
    const consider = (group: AdminNavigationGroup, item: AdminNavigationItem, subGroup?: AdminNavigationSubGroup) => {
        if (!isAdminNavigationPath(pathname, item.path)) return;
        if (!matched || item.path.length > matched.item.path.length) {
            matched = { group, subGroup, item };
        }
    };
    for (const group of adminNavigation) {
        for (const candidate of group.items) consider(group, candidate);
        for (const subGroup of group.subGroups ?? []) {
            for (const candidate of subGroup.items) consider(group, candidate, subGroup);
        }
    }
    return matched;
}

function visibleNavigationGroups(features: Partial<Record<"frontendModelsEnabled", boolean>>) {
    return adminNavigation
        .map((group) => {
            const items = group.items.filter((item) => !item.requireFeature || features[item.requireFeature]);
            const subGroups = (group.subGroups ?? [])
                .map((subGroup) => ({
                    ...subGroup,
                    items: subGroup.items.filter((item) => !item.requireFeature || features[item.requireFeature]),
                }))
                .filter((subGroup) => subGroup.items.length > 0);
            return { ...group, items, subGroups };
        })
        .filter((group) => group.items.length > 0 || group.subGroups.length > 0);
}

function flattenGroupItems(group: AdminNavigationGroup): AdminNavigationItem[] {
    return [...group.items, ...(group.subGroups ?? []).flatMap((subGroup) => subGroup.items)];
}

function flattenGroupSearchEntries(group: AdminNavigationGroup): AdminSearchEntry[] {
    return [
        ...group.items.map((item) => ({ path: item.path, label: item.label, group: group.label, keywords: item.keywords })),
        ...(group.subGroups ?? []).flatMap((subGroup) =>
            subGroup.items.map((item) => ({
                path: item.path,
                label: item.label,
                group: `${group.label} · ${subGroup.label}`,
                keywords: [subGroup.label, item.keywords].filter(Boolean).join(" "),
            })),
        ),
    ];
}

// v4：MaomaoTV 手风琴模式——默认仅展开当前所在分组，保持侧栏紧凑无冗长。
const expandedGroupsStorageKey = "admin-nav-expanded-groups-v4";

function readExpandedGroups(currentGroupKey?: string): Set<string> {
    const fallback = new Set(currentGroupKey ? [currentGroupKey] : ["overview"]);
    if (typeof window === "undefined") return fallback;
    try {
        const saved = JSON.parse(window.localStorage.getItem(expandedGroupsStorageKey) || "null") as string[] | null;
        if (!Array.isArray(saved)) return fallback;
        const validKeys = saved.filter((key) => adminNavigation.some((group) => group.key === key));
        const expandedKey = currentGroupKey && validKeys.includes(currentGroupKey) ? currentGroupKey : validKeys[0];
        return new Set(expandedKey ? [expandedKey] : []);
    } catch {
        return fallback;
    }
}

function adminPopupContainer(node?: HTMLElement) {
    return document.getElementById("admin-root") || node?.closest("[data-admin-root]") || document.body;
}

export function AdminShell() {
    const userId = useUserStore((state) => state.user?.id);
    return (
        <AdminDensityProvider key={userId || "anonymous"} userId={userId}>
            <AdminShellLayout />
        </AdminDensityProvider>
    );
}

function AdminShellLayout() {
    const { density } = useAdminDensity();
    const features = useUserStore((state) => state.features);
    const searchEntries = visibleNavigationGroups(features).flatMap(flattenGroupSearchEntries);
    const appearance = useAppearanceStore((state) => state.appearance);
    const [collapsed, setCollapsed] = useState(readWorkspaceSidebarCollapsed);
    const [searchOpen, setSearchOpen] = useState(false);
    const { key: locationKey } = useLocation();

    useEffect(() => setSearchOpen(false), [locationKey]);

    useEffect(() => {
        const handleShortcut = (event: KeyboardEvent) => {
            if (event.defaultPrevented || event.isComposing || event.altKey || event.shiftKey || !(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "k") return;
            if (event.target instanceof Element && event.target.closest('[role="dialog"], [role="alertdialog"]')) return;
            event.preventDefault();
            setSearchOpen(true);
        };
        window.addEventListener("keydown", handleShortcut);
        return () => window.removeEventListener("keydown", handleShortcut);
    }, []);

    useEffect(() => {
        document.body.classList.add("admin-overlays");
        return () => document.body.classList.remove("admin-overlays");
    }, []);

    useEffect(() => {
        return subscribeWorkspaceSidebarCollapsed(setCollapsed);
    }, []);

    const toggleCollapsed = () => {
        const next = !collapsed;
        setCollapsed(next);
        publishWorkspaceSidebarCollapsed(next);
    };

    return (
        <ConfigProvider locale={zhCN} theme={getIsolatedAdminAntTheme()} getPopupContainer={(node) => adminPopupContainer(node)}>
            <AppFeedbackProvider>
                <main id="admin-root" data-admin-root data-admin-density={density} className="admin-shell flex h-full min-h-0 overflow-hidden">
                    <aside className={cn("admin-sidebar hidden shrink-0 flex-col overflow-hidden lg:flex", collapsed && "is-collapsed")}>
                        <div className="admin-sidebar-identity shrink-0">
                            <AdminTooltip title={collapsed ? appearance.brandName : undefined} placement="right">
                                <div className="flex w-full items-center gap-1.5">
                                    <AppChangelogButton
                                        className={cn("admin-sidebar-brand-button", collapsed && "is-collapsed")}
                                        icon={<BrandLogoFrame className="admin-sidebar-brand-mark grid shrink-0 place-items-center bg-foreground text-background" logoClassName="size-5 object-contain" alt="" fallback={<InfinityIcon className="size-4" />} />}
                                        label={appearance.brandName}
                                        showLabel={!collapsed}
                                        showVersion={false}
                                        labelClassName="admin-sidebar-brand-title"
                                        versionClassName="admin-sidebar-brand-version"
                                    />
                                    {!collapsed ? <span className="admin-sidebar-console-badge">管理台</span> : null}
                                </div>
                            </AdminTooltip>
                        </div>
                        <AdminNavigation collapsed={collapsed} onSearch={() => setSearchOpen(true)} />
                        <div className={cn("admin-sidebar-footer shrink-0", collapsed && "is-collapsed")}>
                            <div className="admin-sidebar-footer-row">
                                <AdminTooltip title={collapsed ? "返回创作台" : undefined} placement="right">
                                    <NavLink to="/" aria-label={collapsed ? "返回创作台" : undefined} className={cn("admin-nav-link", collapsed && "is-collapsed")}>
                                        <Home className="size-4" strokeWidth={1.6} />
                                        {collapsed ? <span className="admin-nav-short-label">返回</span> : <span>返回创作台</span>}
                                    </NavLink>
                                </AdminTooltip>
                                {!collapsed ? (
                                    <button type="button" className="admin-sidebar-collapse-toggle" onClick={toggleCollapsed} aria-label="收起侧栏" title="收起侧栏" aria-expanded={!collapsed}>
                                        <PanelLeftClose className="size-4" strokeWidth={1.7} />
                                    </button>
                                ) : null}
                            </div>
                            {collapsed ? (
                                <button type="button" className="admin-sidebar-collapse-toggle is-collapsed" onClick={toggleCollapsed} aria-label="展开侧栏" title="展开侧栏">
                                    <PanelLeftOpen className="size-4" strokeWidth={1.7} />
                                </button>
                            ) : null}
                        </div>
                    </aside>
                    <section className="relative flex min-w-0 flex-1 flex-col overflow-hidden">
                        <MobileAdminNavigation onSearch={() => setSearchOpen(true)} />
                        <Suspense
                            fallback={
                                <div className="p-8 text-sm" role="status">
                                    正在加载管理页面…
                                </div>
                            }
                        >
                            <Outlet />
                        </Suspense>
                    </section>
                    <AdminGlobalSearch entries={searchEntries} open={searchOpen} onClose={() => setSearchOpen(false)} />
                </main>
            </AppFeedbackProvider>
        </ConfigProvider>
    );
}

export function AdminPageFrame({
    title,
    description,
    actions,
    back,
    scroll = false,
    className,
    children,
}: {
    title: string;
    description?: ReactNode;
    actions?: ReactNode;
    back?: { label: string; onClick: () => void };
    scroll?: boolean;
    className?: string;
    children: ReactNode;
}) {
    const location = useLocation();
    const current = findAdminNavigation(location.pathname);

    return (
        <div className={cn("admin-page-root", scroll && "admin-page-root-scrollable", className)}>
            <div className={cn("admin-page-frame", scroll && "admin-page-frame-scrollable")}>
                <header className="admin-page-header flex shrink-0 flex-col lg:flex-row lg:items-center lg:justify-between">
                    <div className="flex min-w-0 items-center gap-2">
                        {back ? (
                            <AdminTooltip title={back.label}>
                                <button type="button" className="admin-icon-button shrink-0" aria-label={back.label} onClick={back.onClick}>
                                    <ArrowLeft className="size-4" />
                                </button>
                            </AdminTooltip>
                        ) : null}
                        <div className="admin-page-title-block min-w-0">
                            <nav className="admin-page-location" aria-label="当前位置">
                                <span className="admin-page-location-section">{current?.group.label ?? "管理后台"}</span>
                                {current?.subGroup ? (
                                    <>
                                        <span className="admin-page-location-separator" aria-hidden="true">
                                            /
                                        </span>
                                        <span className="admin-page-location-section">{current.subGroup.label}</span>
                                    </>
                                ) : null}
                                <span className="admin-page-location-separator" aria-hidden="true">
                                    /
                                </span>
                                {back && current ? (
                                    <>
                                        <Link to={current.item.path} className="admin-page-location-section is-link">
                                            {current.item.label}
                                        </Link>
                                        <span className="admin-page-location-separator" aria-hidden="true">
                                            /
                                        </span>
                                    </>
                                ) : null}
                                <h1 className="admin-page-title truncate">{title}</h1>
                            </nav>
                            {description ? <p className="admin-page-description">{description}</p> : null}
                        </div>
                    </div>
                    <div className="admin-page-actions flex shrink-0 flex-wrap items-center">
                        {actions}
                        <AdminDensityButton />
                    </div>
                </header>
                {children}
            </div>
        </div>
    );
}

function AdminDensityButton() {
    const { density, toggleDensity } = useAdminDensity();
    return (
        <AdminTooltip title={density === "compact" ? "切换为舒适行距" : "切换为紧凑行距"}>
            <button type="button" className="admin-density-toggle" onClick={toggleDensity} aria-label="紧凑表格行距" aria-pressed={density === "compact"}>
                <Rows3 className="size-4" aria-hidden="true" />
                <span className="admin-density-label">{density === "compact" ? "紧凑" : "舒适"}</span>
            </button>
        </AdminTooltip>
    );
}

function MobileAdminNavigation({ onSearch }: { onSearch: () => void }) {
    const features = useUserStore((state) => state.features);
    const location = useLocation();
    const visibleGroups = visibleNavigationGroups(features);
    // 与桌面侧栏同一规则按前缀匹配；当前页可能因功能关闭而不在菜单里但仍可直达。
    const current = findAdminNavigation(location.pathname);
    const currentItem = current?.item;

    return (
        <nav className="admin-mobile-navigation flex shrink-0 items-center justify-between gap-2 lg:hidden" aria-label="管理后台导航">
            <ShadcnDropdownMenu>
                <ShadcnDropdownMenuTrigger asChild>
                    <button type="button" className="admin-mobile-navigation-trigger" aria-label={`打开管理后台导航，当前页面${currentItem?.label || "未知"}`}>
                        <span className="admin-mobile-navigation-current-icon">{currentItem?.icon}</span>
                        <span className="min-w-0 text-left">
                            <span className="admin-mobile-navigation-eyebrow">{current?.group.label || "管理后台"}</span>
                            <span className="admin-mobile-navigation-current-label">{currentItem?.label || "选择页面"}</span>
                        </span>
                        <ChevronDown className="size-3.5 shrink-0" aria-hidden="true" />
                    </button>
                </ShadcnDropdownMenuTrigger>
                <ShadcnDropdownMenuContent align="start" className="admin-mobile-dropdown-content">
                    {visibleGroups.map((group, groupIndex) => (
                        <div key={group.key}>
                            {groupIndex > 0 ? <ShadcnDropdownMenuSeparator /> : null}
                            <div className="admin-mobile-dropdown-group-label">{group.label}</div>
                            {flattenGroupItems(group).map((item) => {
                                const active = currentItem?.path === item.path;
                                return (
                                    <ShadcnDropdownMenuItem key={item.path} asChild>
                                        <Link to={item.path} className={cn("admin-mobile-navigation-menu-link flex items-center gap-2", active && "font-semibold")}>
                                            {item.icon}
                                            <span>{item.label}</span>
                                        </Link>
                                    </ShadcnDropdownMenuItem>
                                );
                            })}
                        </div>
                    ))}
                </ShadcnDropdownMenuContent>
            </ShadcnDropdownMenu>
            <div className="flex shrink-0 items-center gap-1">
                <button type="button" className="admin-mobile-navigation-action" onClick={onSearch} aria-label="搜索后台功能" aria-haspopup="dialog">
                    <Search className="size-4" aria-hidden="true" />
                </button>
                <button type="button" className="admin-mobile-navigation-action admin-mobile-agent-entry" aria-label="打开 Agent 助手" title="打开 Agent 助手" onClick={() => useGlobalAgentStore.getState().openAgent()}>
                    <Bot className="size-4" />
                </button>
                <AdminTooltip title="返回创作台">
                    <Link to="/" className="admin-mobile-navigation-action" aria-label="返回创作台">
                        <Home className="size-4" aria-hidden="true" />
                    </Link>
                </AdminTooltip>
            </div>
        </nav>
    );
}

function AdminNavigation({ collapsed, onSearch }: { collapsed: boolean; onSearch: () => void }) {
    const features = useUserStore((state) => state.features);
    const location = useLocation();
    const groups = visibleNavigationGroups(features);
    const currentNav = findAdminNavigation(location.pathname);
    const currentGroupKey = currentNav?.group.key;
    const currentSubGroupId = currentNav?.subGroup ? `${currentNav.group.key}:${currentNav.subGroup.key}` : undefined;
    const currentItemPath = currentNav?.item.path;
    const [expandedGroups, setExpandedGroups] = useState(() => readExpandedGroups(currentGroupKey));
    const [expandedSubGroups, setExpandedSubGroups] = useState<Set<string>>(() => new Set(currentSubGroupId ? [currentSubGroupId] : []));

    // 进入某个分组的页面时自动展开该组（以及所属二级分组），避免当前页藏在折叠分组里。
    useEffect(() => {
        if (!currentGroupKey) return;
        setExpandedGroups((current) => (current.size === 1 && current.has(currentGroupKey) ? current : new Set([currentGroupKey])));
    }, [currentGroupKey]);

    useEffect(() => {
        if (!currentSubGroupId) return;
        setExpandedSubGroups((current) => (current.has(currentSubGroupId) ? current : new Set([...current, currentSubGroupId])));
    }, [currentSubGroupId]);

    useEffect(() => {
        window.localStorage.setItem(expandedGroupsStorageKey, JSON.stringify([...expandedGroups]));
    }, [expandedGroups]);

    const toggleGroup = (key: string) => setExpandedGroups((current) => (current.has(key) ? new Set() : new Set([key])));
    const toggleSubGroup = (id: string) =>
        setExpandedSubGroups((current) => {
            const next = new Set(current);
            if (next.has(id)) next.delete(id);
            else next.add(id);
            return next;
        });

    const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

    const renderCollapsedItem = (item: AdminNavigationItem) => {
        const active = currentItemPath ? currentItemPath === item.path : isAdminNavigationPath(location.pathname, item.path);
        return (
            <AdminTooltip key={item.path} delay={100} title={item.label} placement="right">
                <NavLink to={item.path} end={item.path === "/admin"} aria-label={item.label} aria-current={active ? "page" : undefined} className={cn("admin-nav-link is-collapsed", active && "is-active")}>
                    {item.icon}
                    <span className="admin-nav-short-label">{item.shortLabel}</span>
                </NavLink>
            </AdminTooltip>
        );
    };

    const renderTreeItems = (items: AdminNavigationItem[]) =>
        items.map((item) => {
            const hasChildSibling = items.some((other) => other.path !== item.path && other.path.startsWith(`${item.path}/`));
            const active = currentItemPath ? currentItemPath === item.path : isAdminNavigationPath(location.pathname, item.path);
            return (
                <li key={item.path} className="admin-mmt-menu-sub-item">
                    <NavLink to={item.path} end={item.path === "/admin" || hasChildSibling} data-active={active || undefined} aria-current={active ? "page" : undefined} className="admin-mmt-menu-sub-button">
                        <span className="admin-mmt-menu-title">{item.label}</span>
                    </NavLink>
                </li>
            );
        });

    if (collapsed) {
        return (
            <nav className="admin-mmt-navigation admin-sidebar-nav thin-scrollbar flex-1 overflow-y-auto" aria-label="管理后台菜单">
                <AdminTooltip delay={100} title="搜索功能 (Ctrl+K)" placement="right">
                    <button type="button" className="admin-nav-link is-collapsed" onClick={onSearch} aria-label="搜索后台功能" aria-haspopup="dialog">
                        <Search className="size-4" aria-hidden="true" />
                        <span className="admin-nav-short-label">搜索</span>
                    </button>
                </AdminTooltip>
                {groups.map((group) => (
                    <div key={group.key} className="admin-nav-group">
                        <div className="admin-nav-group-items is-collapsed">{flattenGroupItems(group).map(renderCollapsedItem)}</div>
                    </div>
                ))}
            </nav>
        );
    }

    return (
        <nav className="admin-mmt-navigation thin-scrollbar flex-1 overflow-y-auto" aria-label="管理后台菜单">
            <ul className="admin-mmt-menu">
                <li className="admin-mmt-menu-item">
                    <button type="button" className="admin-mmt-menu-button admin-search-trigger" onClick={onSearch} aria-label="搜索后台功能" aria-haspopup="dialog" aria-keyshortcuts="Meta+K Control+K">
                        <Search aria-hidden="true" />
                        <span className="admin-mmt-menu-title">搜索功能</span>
                        <kbd className="admin-search-shortcut" aria-hidden="true">
                            {isMac ? "⌘K" : "Ctrl K"}
                        </kbd>
                    </button>
                </li>
                {groups.map((group) => {
                    if (group.direct) {
                        const item = group.items[0];
                        const active = isAdminNavigationPath(location.pathname, item.path);
                        return (
                            <li key={group.key} className="admin-mmt-menu-item">
                                <NavLink to={item.path} data-active={active || undefined} aria-current={active ? "page" : undefined} className="admin-mmt-menu-button">
                                    {group.icon}
                                    <span className="admin-mmt-menu-title">{item.label}</span>
                                </NavLink>
                            </li>
                        );
                    }
                    const expanded = expandedGroups.has(group.key);
                    const panelId = `admin-nav-group-${group.key}`;
                    const subGroups = group.subGroups ?? [];
                    return (
                        <li key={group.key} className={cn("admin-mmt-menu-item admin-nav-group", group.key === currentGroupKey && "is-current")}>
                            <button type="button" className="admin-nav-group-toggle" aria-expanded={expanded} aria-controls={panelId} onClick={() => toggleGroup(group.key)}>
                                {group.icon}
                                <span className="admin-mmt-menu-title">{group.label}</span>
                                <ChevronRight className="admin-mmt-menu-chevron" aria-hidden="true" />
                            </button>
                            {expanded ? (
                                <ul id={panelId} className="admin-mmt-menu-sub">
                                    {renderTreeItems(group.items)}
                                    {subGroups.map((subGroup) => {
                                        const subId = `${group.key}:${subGroup.key}`;
                                        const subExpanded = expandedSubGroups.has(subId);
                                        const subPanelId = `admin-nav-subgroup-${group.key}-${subGroup.key}`;
                                        return (
                                            <li key={subGroup.key} className="admin-mmt-menu-sub-item">
                                                <button type="button" className="admin-mmt-menu-sub-trigger" aria-expanded={subExpanded} aria-controls={subPanelId} onClick={() => toggleSubGroup(subId)}>
                                                    <span className="admin-mmt-menu-title">{subGroup.label}</span>
                                                    <ChevronRight className="admin-mmt-menu-chevron" aria-hidden="true" />
                                                </button>
                                                {subExpanded ? (
                                                    <ul id={subPanelId} className="admin-mmt-menu-sub admin-mmt-menu-sub-nested">
                                                        {renderTreeItems(subGroup.items)}
                                                    </ul>
                                                ) : null}
                                            </li>
                                        );
                                    })}
                                </ul>
                            ) : null}
                        </li>
                    );
                })}
            </ul>
        </nav>
    );
}
