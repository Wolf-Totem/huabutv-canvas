import { useState } from "react";
import { Link } from "react-router";
import { App, Button, Checkbox, Form, Input, Pagination, Select } from "antd";
import { RefreshCw } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { getAuthSettings, type AuthSettings } from "@/services/api/auth";
import { fetchAdminPlugins, setPluginPlatformAvailability } from "@/services/api/plugins";
import { getVerificationPolicy, saveVerificationPolicy, type VerificationPolicy } from "@/services/api/verification";
import { listSMSChannels, listSMSRecords, testSMSChannel, smsScenes, type SMSChannel, type SMSScene } from "@/services/api/sms";
import { useAuthSettingsStore } from "@/stores/use-auth-settings-store";
import { AdminSettingsTabs } from "./admin-settings-nova";
import { SettingsSectionCard } from "./admin-ui";
import { SMSChannelEditor } from "./sms-channel-editor";
import { AdminModal } from "../ui/overlays";
import { Switch } from "../ui/controls";

type SMSTab = "policy" | "channels" | "records";

const policyLabels = {
    smsLogin: "短信验证码登录",
    emailLogin: "邮箱验证码登录",
    smsPasswordReset: "短信找回密码",
    smsRegistration: "手机号注册",
    emailRegistration: "邮箱注册",
    smsAndEmailRegistration: "注册同时验证短信和邮箱",
} satisfies Record<keyof VerificationPolicy, string>;
const providerNames = { aliyun: "阿里云", tencent: "腾讯云" };
const recordStates = { accepted: "服务商已受理", rejected: "服务商已拒绝", unknown: "受理结果未知" };
const scenesByPolicy = { smsLogin: "login", smsPasswordReset: "password_reset", smsRegistration: "register", smsAndEmailRegistration: "register" } as const;

function methodStatus(key: keyof VerificationPolicy, enabled: boolean, channels: SMSChannel[], settings: AuthSettings) {
    if (!enabled) return "已关闭";
    if (key.endsWith("Registration")) {
        if (!settings.registrationEnabled) return "注册总开关已关闭";
        if (key === "emailRegistration" && settings.emailVerificationRequired === false) return "注册未要求验证联系方式";
    }
    if ((key === "emailLogin" || key === "emailRegistration" || key === "smsAndEmailRegistration") && !settings.emailEnabled) return "邮件服务未启用";
    if (key in scenesByPolicy) {
        const scene = scenesByPolicy[key as keyof typeof scenesByPolicy];
        if (!channels.some((c) => c.enabled && c.pluginEnabled && c.templates.some((t) => t.purpose === scene))) return "缺少此场景的可用短信渠道";
    }
    return "前台已生效";
}

const describeError = (error: unknown) => (error instanceof Error ? error.message : "请求失败，请重试");

export default function SMSSettingsPanel() {
    const { message } = App.useApp();
    const [activeTab, setActiveTab] = useState<SMSTab>("policy");
    const [editor, setEditor] = useState<SMSChannel | null | undefined>(undefined);
    const [testing, setTesting] = useState<SMSChannel | null>(null);
    const [draft, setDraft] = useState<VerificationPolicy | null>(null);
    const [busy, setBusy] = useState(false);
    const [page, setPage] = useState(1);
    const channels = useQuery({ queryKey: ["admin-sms-channels"], queryFn: listSMSChannels });
    const plugins = useQuery({ queryKey: ["admin-sms-plugins"], queryFn: fetchAdminPlugins });
    const [savingPlugin, setSavingPlugin] = useState("");
    const policy = useQuery({ queryKey: ["admin-verification-policy"], queryFn: getVerificationPolicy });
    const effective = useQuery({ queryKey: ["admin-public-auth-settings"], queryFn: getAuthSettings, staleTime: 0 });
    const records = useQuery({ queryKey: ["admin-sms-records", page], queryFn: () => listSMSRecords(page) });
    const selected = draft ?? policy.data;
    const refresh = () => Promise.all([plugins.refetch(), channels.refetch(), policy.refetch(), effective.refetch(), records.refetch(), useAuthSettingsStore.getState().load({ maxAgeMs: 0 })]);

    const submitPolicy = async () => {
        if (!draft || busy) return;
        setBusy(true);
        try {
            await saveVerificationPolicy(draft);
            await refresh();
            setDraft(null);
            message.success("认证策略已保存");
        } catch (error) {
            message.error(describeError(error));
        } finally {
            setBusy(false);
        }
    };

    const trial = async (v: { phone: string; purpose: SMSScene }) => {
        if (!testing || busy) return;
        setBusy(true);
        try {
            await testSMSChannel(testing.id, v.phone.trim(), v.purpose);
            message.success("服务商已受理试发");
            setTesting(null);
        } catch (error) {
            message.error(describeError(error));
        } finally {
            setBusy(false);
            setPage(1);
            void records.refetch();
        }
    };

    return (
        <div className="admin-nova-page">
            <div className="admin-nova-nav">
                <AdminSettingsTabs<SMSTab>
                    ariaLabel="短信与验证码分组"
                    activeKey={activeTab}
                    onChange={setActiveTab}
                    items={[
                        { key: "policy", label: "认证策略", hasDot: Boolean(draft) },
                        { key: "channels", label: "短信渠道" },
                        { key: "records", label: "发送记录" },
                    ]}
                    rightSlot={
                        <div className="admin-nova-actions">
                            <Link to="/admin/plugins" className="admin-nova-btn is-ghost">
                                管理短信插件
                            </Link>
                            <Link to="/admin/settings/access" className="admin-nova-btn is-ghost">
                                登录与注册
                            </Link>
                            <button type="button" className="admin-nova-btn" onClick={() => void refresh()}>
                                <RefreshCw className="size-3.5" strokeWidth={1.75} aria-hidden="true" />
                                刷新状态
                            </button>
                        </div>
                    }
                />
            </div>

            <div className="admin-settings-stack">
                {activeTab === "policy" ? (
                    <SettingsSectionCard title="认证策略" description="可同时开放短信、邮箱和微信登录。右侧状态反映已保存配置。" layout="stacked">
                        {(policy.isError || effective.isError) && <p role="alert">{describeError(policy.error ?? effective.error)}</p>}
                        {selected && policy.data && effective.data && channels.data && (
                            <>
                                {(Object.keys(policyLabels) as (keyof VerificationPolicy)[]).map((k) => (
                                    <div key={k} className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--admin-border)] py-3">
                                        <Checkbox
                                            checked={!!selected[k]}
                                            disabled={busy || ((k === "smsRegistration" || k === "emailRegistration") && selected.smsAndEmailRegistration)}
                                            onChange={(e) => setDraft({ ...selected, [k]: e.target.checked, ...(k === "smsAndEmailRegistration" && e.target.checked ? { smsRegistration: false, emailRegistration: false } : {}) })}
                                        >
                                            {policyLabels[k]}
                                        </Checkbox>
                                        <span className="text-xs text-[var(--admin-text-muted)]">{methodStatus(k, !!policy.data[k], channels.data, effective.data)}</span>
                                    </div>
                                ))}
                                <div className="flex items-center justify-between gap-3 py-3">
                                    <Link to="/admin/settings/access">配置微信登录</Link>
                                    <span className="text-xs text-[var(--admin-text-muted)]">{effective.data.wechatEnabled ? "前台已生效" : "已关闭"}</span>
                                </div>
                                <div className="pt-2">
                                    <Button type="primary" disabled={!draft} loading={busy} onClick={() => void submitPolicy()}>
                                        保存认证策略
                                    </Button>
                                </div>
                            </>
                        )}
                    </SettingsSectionCard>
                ) : null}

                {activeTab === "channels" ? (
                    <SettingsSectionCard title="短信渠道" layout="stacked" description="启用对应插件后，配置签名、凭据和场景模板。相同场景优先使用优先级数值较小的可用渠道。">
                        {plugins.isError && <p role="alert">{describeError(plugins.error)}</p>}
                        {plugins.data?.plugins
                            .filter((plugin) => plugin.management.kind === "sms")
                            .map((plugin) => {
                                const id = plugin.manifest.id;
                                const active = plugins.data.states[id]?.platformAvailable ?? plugin.status === "enabled";
                                return (
                                    <div key={id} className="flex items-center justify-between gap-3 border-b border-[var(--admin-border)] py-3">
                                        <strong>{plugin.manifest.name}</strong>
                                        <Switch
                                            checked={active}
                                            aria-label={"启用" + plugin.manifest.name}
                                            disabled={Boolean(savingPlugin)}
                                            loading={savingPlugin === id}
                                            onChange={async (value) => {
                                                setSavingPlugin(id);
                                                try {
                                                    await setPluginPlatformAvailability(id, value);
                                                    await refresh();
                                                    message.success(value ? "插件已启用，请确认对应渠道及场景模板" : "插件已停用");
                                                } catch (error) {
                                                    message.error(describeError(error));
                                                } finally {
                                                    setSavingPlugin("");
                                                }
                                            }}
                                        />
                                    </div>
                                );
                            })}
                        {channels.isError && <p role="alert">{describeError(channels.error)}</p>}
                        {channels.isLoading && <p className="py-3 text-sm text-[var(--admin-text-muted)]">正在读取渠道…</p>}
                        {channels.data?.length === 0 && <p className="py-3 text-sm text-[var(--admin-text-muted)]">尚未配置短信渠道。</p>}
                        {channels.data?.map((c) => (
                            <div key={c.id} className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--admin-border)] py-3">
                                <div>
                                    <strong>{c.name}</strong>
                                    <div className="text-xs text-[var(--admin-text-secondary)]">
                                        {providerNames[c.provider]} · {c.pluginEnabled ? "插件已启用" : "插件已停用"} · {c.enabled ? "渠道已启用" : "渠道已停用"}
                                    </div>
                                    <small className="text-xs text-[var(--admin-text-muted)]">
                                        {c.templates.map((t) => smsScenes[t.purpose]).join("、")} · 日限额 {c.dailyLimit}
                                    </small>
                                </div>
                                <div className="flex gap-2">
                                    <Button onClick={() => setEditor(c)}>编辑渠道</Button>
                                    <Button disabled={!c.pluginEnabled || !c.enabled} onClick={() => setTesting(c)}>
                                        试发
                                    </Button>
                                </div>
                            </div>
                        ))}
                        <div className="pt-3">
                            <Button type="primary" onClick={() => setEditor(null)}>
                                新增渠道
                            </Button>
                        </div>
                    </SettingsSectionCard>
                ) : null}

                {activeTab === "records" ? (
                    <SettingsSectionCard title="短信发送记录" description="服务商受理后，实际送达情况以供应商回执为准。结果未知时请先核对流水。" layout="stacked">
                        {records.isError && <p role="alert">{describeError(records.error)}</p>}
                        {records.data?.items.length === 0 && <p className="py-4 text-sm text-[var(--admin-text-muted)]">暂无发送记录。</p>}
                        {records.data?.items.map((r) => (
                            <div key={r.id} className="flex flex-wrap justify-between gap-3 border-b border-[var(--admin-border)] py-3">
                                <div>
                                    {r.maskedPhone} · {r.purpose.startsWith("test:") ? "试发 · " : ""}
                                    {smsScenes[r.purpose.replace(/^test:/, "") as SMSScene] ?? r.purpose}
                                    <small className="block text-xs text-[var(--admin-text-muted)]">
                                        {new Date(r.createdAt).toLocaleString()} · {r.channelName}
                                    </small>
                                </div>
                                <div className="text-right">
                                    <span className="text-sm font-medium">{recordStates[r.state]}</span>
                                    <small className="block text-xs text-[var(--admin-text-muted)]">{[r.errorCode, r.requestId].filter(Boolean).join(" · ")}</small>
                                </div>
                            </div>
                        ))}
                        {(records.data?.total ?? 0) > 20 && (
                            <div className="pt-3">
                                <Pagination current={page} pageSize={20} showSizeChanger={false} total={records.data?.total} onChange={setPage} />
                            </div>
                        )}
                    </SettingsSectionCard>
                ) : null}
            </div>

            {editor !== undefined && (
                <SMSChannelEditor
                    channel={editor}
                    onClose={() => setEditor(undefined)}
                    onSaved={() => {
                        setEditor(undefined);
                        refresh();
                    }}
                />
            )}
            {testing && (
                <AdminModal
                    open
                    title={"试发 · " + testing.name}
                    footer={null}
                    onCancel={() => {
                        if (!busy) setTesting(null);
                    }}
                >
                    <p>确认后将向填写的号码发送一条真实短信，供应商可能计费。</p>
                    <Form layout="vertical" onFinish={trial} initialValues={{ purpose: testing.templates[0]?.purpose }} disabled={busy}>
                        <Form.Item name="purpose" label="场景" rules={[{ required: true }]}>
                            <Select options={testing.templates.map((t) => ({ value: t.purpose, label: smsScenes[t.purpose] }))} />
                        </Form.Item>
                        <Form.Item name="phone" label="接收手机号" rules={[{ required: true, pattern: /^(\+86)?1[3-9]\d{9}$/, message: "请输入大陆手机号" }]}>
                            <Input type="tel" />
                        </Form.Item>
                        <Button htmlType="submit" type="primary" loading={busy}>
                            确认发送测试短信
                        </Button>
                    </Form>
                </AdminModal>
            )}
        </div>
    );
}
