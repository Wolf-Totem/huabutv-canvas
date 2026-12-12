import { useCallback, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Input, InputNumber } from "antd";
import { BookOpen, Check, Clapperboard, Copy, Image as ImageIcon, KeyRound, Layers, Pencil, RefreshCw, ShieldCheck, Sparkles, Trash2, Zap } from "lucide-react";

import { WorkspacePage } from "@/components/layout/workspace-page";
import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { AppModal } from "@/components/ui/product/app-modal";
import { getAppearanceBrandName, useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";

import { buildMCPClientConfig, buildMCPQuickTestPrompt, MCP_CAPABILITY_HIGHLIGHTS, MCP_CLIENT_OPTIONS, MCP_FAQ_ITEMS, MCP_PROMPT_TEMPLATES, MCP_TOOL_DIRECTORY, MCP_TUTORIAL_STEPS, type MCPAuthMode, type MCPClientId } from "./mcp-client-guides";
import { createMCPPortalToken, formatMCPAccountCredits, formatMCPAccountGroup, formatMCPTokenPrefix, getMCPPortalOverview, revokeMCPPortalToken, tokenDailyLimitToCredits, updateMCPPortalToken, type MCPTokenRecord } from "./mcp-portal-api";
import "./third-party-mcp.css";

const MCP_PORTAL_QUERY_KEY = ["third-party-mcp-portal"] as const;

type TutorialTab = "steps" | "tools" | "faq";

const HIGHLIGHT_ICONS = {
    models: Zap,
    drama: Clapperboard,
    assets: ImageIcon,
    sync: Layers,
} as const;

function formatShortTime(raw?: string): string {
    if (!raw) return "—";
    const parsed = new Date(raw);
    if (Number.isNaN(parsed.getTime())) return raw;
    return parsed.toLocaleString("zh-CN", { hour12: false, month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

export default function ThirdPartyMcpPage() {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const tutorialRef = useRef<HTMLElement | null>(null);
    const user = useUserStore((state) => state.user);
    const appearanceBrand = useAppearanceStore((state) => state.appearance.brandName);
    const brandName = appearanceBrand || getAppearanceBrandName();

    const [clientId, setClientId] = useState<MCPClientId>("trae");
    const [authMode, setAuthMode] = useState<MCPAuthMode>("bearer");
    const [tutorialTab, setTutorialTab] = useState<TutorialTab>("steps");
    const [keyName, setKeyName] = useState("");
    const [dailyCredits, setDailyCredits] = useState<number>(200);
    const [rpmLimit, setRpmLimit] = useState<number>(10);
    const [latestToken, setLatestToken] = useState<string>("");
    const [copiedKey, setCopiedKey] = useState<string>("");
    const [editingToken, setEditingToken] = useState<MCPTokenRecord | null>(null);
    const [editName, setEditName] = useState<string>("");
    const [editDailyCredits, setEditDailyCredits] = useState<number>(200);
    const [editRpmLimit, setEditRpmLimit] = useState<number>(10);

    const overviewQuery = useQuery({
        queryKey: MCP_PORTAL_QUERY_KEY,
        queryFn: ({ signal }) => getMCPPortalOverview(signal),
        staleTime: 15_000,
        retry: 1,
    });

    const data = overviewQuery.data;
    const defaultMcpUrl = typeof window !== "undefined" ? `${window.location.origin}/mcp-service/mcp` : "https://mcp.huabu.app/mcp";
    const mcpUrl = data?.mcpUrl || defaultMcpUrl;
    const resolvedBrand = data?.brandName || brandName;
    const activeClient = useMemo(() => MCP_CLIENT_OPTIONS.find((item) => item.id === clientId) || MCP_CLIENT_OPTIONS[0], [clientId]);

    const configText = useMemo(() => buildMCPClientConfig(clientId, authMode, mcpUrl, latestToken, resolvedBrand), [clientId, authMode, mcpUrl, latestToken, resolvedBrand]);
    const quickTestPrompt = useMemo(() => buildMCPQuickTestPrompt(resolvedBrand), [resolvedBrand]);
    const mediaTools = useMemo(() => MCP_TOOL_DIRECTORY.filter((item) => item.category === "media"), []);
    const dramaTools = useMemo(() => MCP_TOOL_DIRECTORY.filter((item) => item.category === "drama"), []);

    const copyText = useCallback(
        async (text: string, key: string, successLabel: string) => {
            try {
                await navigator.clipboard.writeText(text);
                setCopiedKey(key);
                message.success(successLabel);
                window.setTimeout(() => {
                    setCopiedKey((current) => (current === key ? "" : current));
                }, 1800);
            } catch {
                message.error("浏览器未允许写入剪贴板，请手动选中复制");
            }
        },
        [message],
    );

    const createMutation = useMutation({
        mutationFn: () =>
            createMCPPortalToken({
                name: keyName.trim() || `${activeClient.label} 专属密钥`,
                dailyCredits: Number.isFinite(dailyCredits) ? Math.max(0, Math.floor(dailyCredits)) : 200,
                rpmLimit: Number.isFinite(rpmLimit) ? Math.min(120, Math.max(1, Math.floor(rpmLimit))) : 10,
            }),
        onSuccess: (created) => {
            setLatestToken(created.token);
            setKeyName("");
            setAuthMode("bearer");
            message.success("专属密钥已生成，并自动填入上方接入配置");
            void queryClient.invalidateQueries({ queryKey: MCP_PORTAL_QUERY_KEY });
        },
        onError: (err) => {
            message.error(err instanceof Error ? err.message : "生成密钥失败，请稍后重试");
        },
    });

    const revokeMutation = useMutation({
        mutationFn: (tokenId: string) => revokeMCPPortalToken(tokenId),
        onSuccess: () => {
            message.success("密钥已吊销，外部客户端立即失效");
            void queryClient.invalidateQueries({ queryKey: MCP_PORTAL_QUERY_KEY });
        },
        onError: (err) => {
            message.error(err instanceof Error ? err.message : "吊销密钥失败");
        },
    });

    const updateMutation = useMutation({
        mutationFn: ({ tokenId, name, dailyCredits: nextDaily, rpmLimit: nextRpm }: { tokenId: string; name: string; dailyCredits: number; rpmLimit: number }) =>
            updateMCPPortalToken(tokenId, {
                name,
                dailyCredits: nextDaily,
                rpmLimit: nextRpm,
            }),
        onSuccess: () => {
            setEditingToken(null);
            message.success("密钥设置已更新，原密钥不变且立即生效");
            void queryClient.invalidateQueries({ queryKey: MCP_PORTAL_QUERY_KEY });
        },
        onError: (err) => {
            message.error(err instanceof Error ? err.message : "更新密钥设置失败");
        },
    });

    const openEditModal = useCallback((tok: MCPTokenRecord) => {
        setEditingToken(tok);
        setEditName(tok.name);
        setEditDailyCredits(tokenDailyLimitToCredits(tok));
        setEditRpmLimit(tok.rpmLimit || 10);
    }, []);

    const handleSaveEdit = useCallback(() => {
        if (!editingToken) return;
        const trimmedName = editName.trim();
        if (!trimmedName) {
            message.warning("密钥名称不能为空");
            return;
        }
        updateMutation.mutate({
            tokenId: editingToken.id,
            name: trimmedName,
            dailyCredits: Number.isFinite(editDailyCredits) ? Math.min(1_000_000, Math.max(0, Math.floor(editDailyCredits))) : 0,
            rpmLimit: Number.isFinite(editRpmLimit) ? Math.min(120, Math.max(1, Math.floor(editRpmLimit))) : 10,
        });
    }, [editDailyCredits, editName, editRpmLimit, editingToken, message, updateMutation]);

    const accountName = data?.account?.displayName || data?.account?.username || user?.displayName || user?.username || "当前账号";
    const accountGroup = formatMCPAccountGroup(data?.account);
    const formattedCredits = formatMCPAccountCredits(data?.account);
    const availableCredits = formattedCredits || (overviewQuery.isLoading ? "读取中…" : "—");
    const reservedCredits = data?.account?.reservedMicrocredits ? data.account.reservedCredits : "";
    const todaySpent = data?.todaySpentCredits ?? "0";
    const tokens = data?.tokens || [];
    const usage = data?.usage || [];

    return (
        <WorkspacePage>
            <div className="huabu-mcp-page">
                <header className="huabu-mcp-hero">
                    <span className="huabu-mcp-pill">
                        <span className="huabu-mcp-pill-dot" aria-hidden />
                        Remote MCP + OAuth 2.1 · 支持画布生图生视频与短剧制作
                    </span>
                    <h1 className="huabu-mcp-hero-title">三方智能体mcp，让你的 Agent 开始创作</h1>
                    <p className="huabu-mcp-hero-desc">
                        通过标准远程 MCP 与 OAuth 2.1 协议，让 Trae、WorkBuddy、Qoder、Cherry Studio、Codex、Claude Code、Cursor、Antigravity 与 OpenClaw 直接调用你的「{resolvedBrand}」账号生图、生视频、读写资产库并协作制作短剧。
                    </p>
                    <div className="huabu-mcp-endpoint-bar">
                        <span className="huabu-mcp-endpoint-label">MCP 服务地址</span>
                        <span className="huabu-mcp-endpoint-url">{mcpUrl}</span>
                        <Button size="small" icon={copiedKey === "endpoint" ? <Check className="size-3.5" /> : <Copy className="size-3.5" />} onClick={() => void copyText(mcpUrl, "endpoint", "已复制 MCP 服务地址")}>
                            {copiedKey === "endpoint" ? "已复制" : "复制地址"}
                        </Button>
                        <Button size="small" icon={<BookOpen className="size-3.5" />} onClick={() => tutorialRef.current?.scrollIntoView({ behavior: "smooth", block: "start" })}>
                            使用教程
                        </Button>
                    </div>
                </header>

                {overviewQuery.isError ? (
                    <div className="huabu-mcp-error-bar" role="alert">
                        <span>{overviewQuery.error instanceof Error ? overviewQuery.error.message : "读取三方智能体mcp 状态失败，请检查独立 MCP 服务是否已启动。"}</span>
                        <Button size="small" icon={<RefreshCw className="size-3.5" />} onClick={() => void overviewQuery.refetch()}>
                            重试
                        </Button>
                    </div>
                ) : null}

                <section className="huabu-mcp-card" aria-label="一键接入三方智能体">
                    <div className="huabu-mcp-setup-head">
                        <div className="huabu-mcp-client-tabs" role="tablist" aria-label="选择外部 AI 工具">
                            {MCP_CLIENT_OPTIONS.map((item) => (
                                <button key={item.id} type="button" role="tab" aria-selected={clientId === item.id} className={`huabu-mcp-client-tab ${clientId === item.id ? "is-active" : ""}`} onClick={() => setClientId(item.id)}>
                                    {item.label}
                                </button>
                            ))}
                        </div>
                        <SegmentedControl<MCPAuthMode>
                            size="sm"
                            ariaLabel="认证方式"
                            value={authMode}
                            onChange={setAuthMode}
                            options={[
                                { value: "bearer", label: "专属密钥（推荐）" },
                                { value: "oauth", label: "OAuth 2.1 免密" },
                            ]}
                        />
                    </div>

                    <div className="huabu-mcp-setup-grid">
                        <div className="huabu-mcp-step-pane">
                            <h2 className="huabu-mcp-step-title">
                                <span className="huabu-mcp-step-index">1</span>
                                复制并发送以下配置给你的 Agent
                            </h2>
                            <p className="huabu-mcp-step-hint">{activeClient.hint}</p>
                            <div className="huabu-mcp-code-wrap">
                                <Button
                                    size="small"
                                    type="primary"
                                    className="huabu-mcp-code-copy"
                                    icon={copiedKey === "config" ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                                    onClick={() => void copyText(configText, "config", `已复制 ${activeClient.label} 配置`)}
                                >
                                    {copiedKey === "config" ? "已复制" : "一键复制"}
                                </Button>
                                <pre className="huabu-mcp-code">{configText}</pre>
                            </div>
                        </div>

                        <div className="huabu-mcp-step-pane">
                            <h2 className="huabu-mcp-step-title">
                                <span className="huabu-mcp-step-index">2</span>
                                连接账户，开始创作
                            </h2>
                            <p className="huabu-mcp-step-hint">直接沿用当前已登录的「{resolvedBrand}」账号与积分，无需二次登录。生成成品自动写入资产库，短剧改动实时同步到短剧制作台。</p>
                            <div className="huabu-mcp-account-stats">
                                <div className="huabu-mcp-stat-box">
                                    <span className="huabu-mcp-stat-label">当前登录账号</span>
                                    <span className="huabu-mcp-stat-value" title={accountName}>
                                        {accountName}
                                    </span>
                                    <span className="huabu-mcp-stat-sub">分组：{accountGroup}</span>
                                </div>
                                <div className="huabu-mcp-stat-box">
                                    <span className="huabu-mcp-stat-label">可用积分</span>
                                    <span className="huabu-mcp-stat-value" title={availableCredits}>
                                        {availableCredits}
                                    </span>
                                    <span className="huabu-mcp-stat-sub">
                                        今日 MCP 已用：{todaySpent} 积分{reservedCredits ? ` · 冻结中：${reservedCredits}` : ""}
                                    </span>
                                </div>
                            </div>
                            <div className="huabu-mcp-oauth-note">
                                <ShieldCheck className="size-4 shrink-0" />
                                <span>已支持 OAuth 2.1（PKCE + 动态客户端注册）、15 个画布/短剧工具与单密钥防烧钱日上限</span>
                            </div>
                        </div>
                    </div>
                </section>

                <section className="huabu-mcp-section" aria-label="密钥与防烧钱限额管理">
                    <div className="huabu-mcp-card">
                        <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
                            <div>
                                <h2 className="huabu-mcp-section-title !mb-1">密钥与防烧钱限额管理</h2>
                                <p className="huabu-mcp-step-hint">为每个外部工具单独生成密钥，可分别限制「每日最多花多少积分」与「每分钟最多调几次」，超过自动拦停。</p>
                            </div>
                            <Button size="small" icon={<RefreshCw className="size-3.5" />} loading={overviewQuery.isFetching} onClick={() => void overviewQuery.refetch()}>
                                刷新状态
                            </Button>
                        </div>

                        <div className="huabu-mcp-key-form">
                            <div className="huabu-mcp-field">
                                <label htmlFor="huabu-mcp-key-name">密钥名称（区分哪个工具在用）</label>
                                <Input id="huabu-mcp-key-name" value={keyName} onChange={(e) => setKeyName(e.target.value)} placeholder={`例如：我的 ${activeClient.label}`} maxLength={60} />
                            </div>
                            <div className="huabu-mcp-field">
                                <label htmlFor="huabu-mcp-daily-cap">每日积分上限（0=不限）</label>
                                <InputNumber id="huabu-mcp-daily-cap" min={0} max={1_000_000} value={dailyCredits} onChange={(val) => setDailyCredits(typeof val === "number" ? val : 0)} style={{ width: "100%" }} />
                            </div>
                            <div className="huabu-mcp-field">
                                <label htmlFor="huabu-mcp-rpm-cap">频率上限（次/分钟）</label>
                                <InputNumber id="huabu-mcp-rpm-cap" min={1} max={120} value={rpmLimit} onChange={(val) => setRpmLimit(typeof val === "number" ? val : 10)} style={{ width: "100%" }} />
                            </div>
                            <Button type="primary" icon={<KeyRound className="size-3.5" />} loading={createMutation.isPending} onClick={() => createMutation.mutate()}>
                                生成专属密钥
                            </Button>
                        </div>

                        {latestToken ? (
                            <div className="huabu-mcp-reveal">
                                <div className="min-w-0 flex-1">
                                    <div className="text-xs text-[var(--text-secondary)]">新密钥仅完整展示这一次，并已自动填入上方配置框：</div>
                                    <code>{latestToken}</code>
                                </div>
                                <div className="flex shrink-0 items-center gap-2">
                                    <Button size="small" type="primary" icon={copiedKey === "token" ? <Check className="size-3.5" /> : <Copy className="size-3.5" />} onClick={() => void copyText(latestToken, "token", "已复制专属密钥")}>
                                        复制密钥
                                    </Button>
                                    <Button size="small" onClick={() => setLatestToken("")}>
                                        隐藏
                                    </Button>
                                </div>
                            </div>
                        ) : null}

                        <div className="huabu-mcp-table-wrap">
                            {tokens.length === 0 ? (
                                <div className="huabu-mcp-empty">还没有已生成的密钥，点击上方「生成专属密钥」即可开始接入。</div>
                            ) : (
                                <table className="huabu-mcp-table">
                                    <thead>
                                        <tr>
                                            <th>名称</th>
                                            <th>类型</th>
                                            <th>前缀</th>
                                            <th>今日已用 / 每日上限</th>
                                            <th>频率上限</th>
                                            <th>状态</th>
                                            <th>操作</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {tokens.map((tok) => {
                                            const revoked = Boolean(tok.revokedAt);
                                            const limitLabel = tok.dailyLimitMicrocredits > 0 ? `${tok.dailyLimitCredits} 积分` : "不限";
                                            return (
                                                <tr key={tok.id}>
                                                    <td className="font-medium text-[var(--text-primary)]">{tok.name}</td>
                                                    <td>{tok.kind === "oauth" ? "OAuth 授权" : "专属密钥"}</td>
                                                    <td>
                                                        <code className="font-mono">{formatMCPTokenPrefix(tok.tokenPrefix)}</code>
                                                    </td>
                                                    <td>
                                                        {tok.todaySpentCredits} / {limitLabel}
                                                    </td>
                                                    <td>{tok.rpmLimit} 次/分</td>
                                                    <td>
                                                        <span className={`huabu-mcp-status ${revoked ? "is-muted" : "is-ok"}`}>{revoked ? "已吊销" : "生效中"}</span>
                                                    </td>
                                                    <td>
                                                        {revoked ? (
                                                            <span className="text-[var(--text-tertiary)]">—</span>
                                                        ) : (
                                                            <div className="huabu-mcp-row-actions">
                                                                <Button size="small" type="text" icon={<Pencil className="size-3.5" />} onClick={() => openEditModal(tok)}>
                                                                    编辑
                                                                </Button>
                                                                <Button
                                                                    size="small"
                                                                    danger
                                                                    type="text"
                                                                    icon={<Trash2 className="size-3.5" />}
                                                                    loading={revokeMutation.isPending && revokeMutation.variables === tok.id}
                                                                    onClick={() => revokeMutation.mutate(tok.id)}
                                                                >
                                                                    吊销
                                                                </Button>
                                                            </div>
                                                        )}
                                                    </td>
                                                </tr>
                                            );
                                        })}
                                    </tbody>
                                </table>
                            )}
                        </div>
                    </div>
                </section>

                <section ref={tutorialRef} className="huabu-mcp-section" aria-label="新手接入使用教程">
                    <div className="huabu-mcp-card">
                        <div className="huabu-mcp-tutorial-head">
                            <div>
                                <h2 className="huabu-mcp-section-title !mb-1">新手使用教程与工具速查</h2>
                                <p className="huabu-mcp-step-hint">3 分钟跑通外部 AI 接入，生图、生视频、读写资产库和短剧制作都能直接通过对话完成。</p>
                            </div>
                            <SegmentedControl<TutorialTab>
                                size="sm"
                                ariaLabel="教程分页"
                                value={tutorialTab}
                                onChange={setTutorialTab}
                                options={[
                                    { value: "steps", label: "4 步上手教程" },
                                    { value: "tools", label: `支持的 ${MCP_TOOL_DIRECTORY.length} 个工具` },
                                    { value: "faq", label: "常见问题与安全" },
                                ]}
                            />
                        </div>

                        {tutorialTab === "steps" ? (
                            <>
                                <div className="huabu-mcp-steps-grid">
                                    {MCP_TUTORIAL_STEPS.map((item) => (
                                        <div key={item.step} className="huabu-mcp-step-card">
                                            <div className="huabu-mcp-step-card-title">
                                                <span className="huabu-mcp-step-index">{item.step}</span>
                                                <span>{item.title}</span>
                                            </div>
                                            <p>{item.summary}</p>
                                            {item.tip ? <div className="huabu-mcp-step-tip">小贴士：{item.tip}</div> : null}
                                        </div>
                                    ))}
                                </div>
                                <div className="huabu-mcp-quick-test">
                                    <div className="min-w-0 flex-1">
                                        <div className="text-xs font-medium text-[var(--text-primary)]">连通测试话术（免费查询，不扣积分）：</div>
                                        <div className="mt-1 text-xs text-[var(--text-secondary)]">{quickTestPrompt}</div>
                                    </div>
                                    <Button
                                        size="small"
                                        type="primary"
                                        icon={copiedKey === "quick-test" ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                                        onClick={() => void copyText(quickTestPrompt, "quick-test", "已复制测试话术，直接发给外部 AI 即可")}
                                    >
                                        {copiedKey === "quick-test" ? "已复制" : "复制测试话术"}
                                    </Button>
                                </div>
                            </>
                        ) : tutorialTab === "tools" ? (
                            <div className="huabu-mcp-tool-groups">
                                <div className="huabu-mcp-tool-group">
                                    <h3>画布生图、生视频与资产库（{mediaTools.length} 个）</h3>
                                    <div className="huabu-mcp-tool-list">
                                        {mediaTools.map((tool) => (
                                            <div key={tool.name} className="huabu-mcp-tool-item">
                                                <div className="huabu-mcp-tool-item-head">
                                                    <span className="text-xs font-medium text-[var(--text-primary)]">
                                                        {tool.label} · <code className="font-mono text-[11px]">{tool.name}</code>
                                                    </span>
                                                    <span className={`huabu-mcp-status ${tool.billing === "free" ? "is-ok" : "is-muted"}`}>{tool.billing === "free" ? "免费读取" : "按站内价计费"}</span>
                                                </div>
                                                <div className="huabu-mcp-tool-item-desc">{tool.description}</div>
                                            </div>
                                        ))}
                                    </div>
                                </div>
                                <div className="huabu-mcp-tool-group">
                                    <h3>短剧制作专属工具（{dramaTools.length} 个）</h3>
                                    <div className="huabu-mcp-tool-list">
                                        {dramaTools.map((tool) => (
                                            <div key={tool.name} className="huabu-mcp-tool-item">
                                                <div className="huabu-mcp-tool-item-head">
                                                    <span className="text-xs font-medium text-[var(--text-primary)]">
                                                        {tool.label} · <code className="font-mono text-[11px]">{tool.name}</code>
                                                    </span>
                                                    <span className={`huabu-mcp-status ${tool.billing === "free" ? "is-ok" : "is-muted"}`}>{tool.billing === "free" ? "免费读写" : "触发生成计费"}</span>
                                                </div>
                                                <div className="huabu-mcp-tool-item-desc">{tool.description}</div>
                                            </div>
                                        ))}
                                    </div>
                                </div>
                            </div>
                        ) : (
                            <div className="huabu-mcp-faq-list">
                                {MCP_FAQ_ITEMS.map((faq) => (
                                    <div key={faq.question} className="huabu-mcp-faq-item">
                                        <h3>{faq.question}</h3>
                                        <p>{faq.answer}</p>
                                    </div>
                                ))}
                            </div>
                        )}
                    </div>
                </section>

                <section className="huabu-mcp-section" aria-label="能力说明">
                    <h2 className="huabu-mcp-section-title is-centered">看看三方智能体mcp 能做什么</h2>
                    <div className="huabu-mcp-highlights">
                        {MCP_CAPABILITY_HIGHLIGHTS.map((item) => {
                            const Icon = HIGHLIGHT_ICONS[item.id] || Zap;
                            return (
                                <article key={item.id} className="huabu-mcp-highlight-card">
                                    <span className="huabu-mcp-highlight-icon" aria-hidden>
                                        <Icon className="size-4" />
                                    </span>
                                    <h3>{item.title}</h3>
                                    <p>{item.description}</p>
                                </article>
                            );
                        })}
                    </div>
                </section>

                <section className="huabu-mcp-section" aria-label="示例对话提示词">
                    <h2 className="huabu-mcp-section-title is-centered">示例对话提示词</h2>
                    <div className="huabu-mcp-prompts">
                        {MCP_PROMPT_TEMPLATES.map((tpl) => {
                            const text = tpl.buildPrompt(resolvedBrand);
                            return (
                                <article key={tpl.id} className="huabu-mcp-prompt-card">
                                    <div>
                                        <span className="huabu-mcp-prompt-badge">{tpl.badge}</span>
                                        <h3>
                                            <Sparkles className="size-4 shrink-0" />
                                            {tpl.title}
                                        </h3>
                                        <p>{text}</p>
                                    </div>
                                    <div className="huabu-mcp-prompt-actions">
                                        <Button size="small" icon={copiedKey === tpl.id ? <Check className="size-3.5" /> : <Copy className="size-3.5" />} onClick={() => void copyText(text, tpl.id, `已复制「${tpl.title}」提示词`)}>
                                            {copiedKey === tpl.id ? "已复制" : "一键复制"}
                                        </Button>
                                    </div>
                                </article>
                            );
                        })}
                    </div>
                </section>

                <section className="huabu-mcp-section" aria-label="最近调用记录">
                    <div className="huabu-mcp-card">
                        <h2 className="huabu-mcp-section-title">最近调用记录（近 30 条）</h2>
                        <div className="huabu-mcp-table-wrap !mt-0">
                            {usage.length === 0 ? (
                                <div className="huabu-mcp-empty">暂无调用记录，外部 AI 客户端连上来调用工具后会自动显示在这里。</div>
                            ) : (
                                <table className="huabu-mcp-table">
                                    <thead>
                                        <tr>
                                            <th>时间</th>
                                            <th>工具</th>
                                            <th>模型 / 任务号</th>
                                            <th>预估积分</th>
                                            <th>结果</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {usage.map((item) => (
                                            <tr key={item.id}>
                                                <td>{formatShortTime(item.createdAt)}</td>
                                                <td>
                                                    <code className="font-mono">{item.toolName}</code>
                                                </td>
                                                <td>{[item.model, item.taskId].filter(Boolean).join(" · ") || "—"}</td>
                                                <td>{item.chargeCredits}</td>
                                                <td>
                                                    <span className={`huabu-mcp-status ${item.status === "ok" ? "is-ok" : "is-err"}`} title={item.errorText || undefined}>
                                                        {item.status === "ok" ? "成功" : item.errorText || item.status}
                                                    </span>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            )}
                        </div>
                    </div>
                </section>

                <AppModal
                    open={Boolean(editingToken)}
                    title="编辑密钥设置"
                    okText="保存修改"
                    cancelText="取消"
                    confirmLoading={updateMutation.isPending}
                    onOk={handleSaveEdit}
                    onCancel={() => {
                        if (!updateMutation.isPending) setEditingToken(null);
                    }}
                    width={460}
                >
                    {editingToken ? (
                        <div className="huabu-mcp-edit-modal-body">
                            <div className="huabu-mcp-edit-meta">
                                <span>
                                    密钥前缀：<code>{formatMCPTokenPrefix(editingToken.tokenPrefix)}</code>
                                </span>
                                <span>类型：{editingToken.kind === "oauth" ? "OAuth 授权" : "专属密钥"}</span>
                            </div>
                            <div className="huabu-mcp-field">
                                <label htmlFor="huabu-mcp-edit-name">密钥名称（方便区分哪个工具在用）</label>
                                <Input id="huabu-mcp-edit-name" value={editName} onChange={(e) => setEditName(e.target.value)} onPressEnter={handleSaveEdit} placeholder="例如：我的 Trae" maxLength={60} />
                            </div>
                            <div className="huabu-mcp-edit-grid">
                                <div className="huabu-mcp-field">
                                    <label htmlFor="huabu-mcp-edit-daily">每日积分上限（0=不限）</label>
                                    <InputNumber id="huabu-mcp-edit-daily" min={0} max={1_000_000} value={editDailyCredits} onChange={(val) => setEditDailyCredits(typeof val === "number" ? val : 0)} style={{ width: "100%" }} />
                                </div>
                                <div className="huabu-mcp-field">
                                    <label htmlFor="huabu-mcp-edit-rpm">频率上限（次/分钟）</label>
                                    <InputNumber id="huabu-mcp-edit-rpm" min={1} max={120} value={editRpmLimit} onChange={(val) => setEditRpmLimit(typeof val === "number" ? val : 10)} style={{ width: "100%" }} />
                                </div>
                            </div>
                            <p className="huabu-mcp-edit-tip">保存后立即生效，原密钥内容不变，无需去 Trae、WorkBuddy、Cursor 等工具里重新粘贴配置。</p>
                        </div>
                    ) : null}
                </AppModal>
            </div>
        </WorkspacePage>
    );
}
