import { App, Form, InputNumber } from "antd";
import { AlertTriangle, CircleAlert, History, Infinity as InfinityIcon, Loader2, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useBlocker } from "react-router";

import { getAdminRuntimePolicySetting, getAdminSelfUseRuntimePolicy, resetAdminRuntimePolicySetting, updateAdminRuntimePolicySetting, type RuntimePolicySetting } from "@/services/api/auth";
import { refreshGlobalConfigBootstrap } from "@/stores/use-global-config-store";
import { useAdminContext } from "../admin-context";
import { AdminSettingsPage, AdminSettingsSearchInput, AdminSettingsTabs } from "../components/admin-settings-nova";
import { AdminStatusBadge } from "../components/admin-ui";
import "./runtime-policy-settings-page.css";

type PolicyGroup = "resource" | "storage" | "task" | "request";
type RuntimePolicyDraft = Pick<RuntimePolicySetting, "resource" | "storage" | "task" | "request">;
type PolicyField = {
    group: PolicyGroup;
    subGroup?: string;
    name: string;
    label: string;
    extra: string;
    unit: string;
    min?: number;
    max: number;
};
type PolicySectionDefinition = {
    id: string;
    title: string;
    shortTitle: string;
    description: string;
    fields: PolicyField[];
    hotReload?: boolean;
};

const resourceFields: PolicyField[] = [
    { group: "resource", subGroup: "文件大小与容量", name: "resourceUploadMB", label: "普通资源单文件", extra: "素材上传和远程导入的单文件上限", unit: "MB", max: 999 },
    { group: "resource", subGroup: "文件大小与容量", name: "generatedFileMB", label: "单个生成资源", extra: "上游生成结果落库的单文件上限", unit: "MB", max: 999 },
    { group: "resource", subGroup: "文件大小与容量", name: "dailyUploadMB", label: "每日上传总量", extra: "单账号按自然日累计上传总上限", unit: "MB", max: 999_999 },
    { group: "resource", subGroup: "文件大小与容量", name: "storedFileGB", label: "账号文件总量", extra: "资源文件与 Agent 会话附件总容量", unit: "GB", max: 999 },
    { group: "resource", subGroup: "记录条数上限", name: "assetCount", label: "素材数量", extra: "单账号最多可保存的素材条数", unit: "条", max: 999_999_999 },
    { group: "resource", subGroup: "记录条数上限", name: "canvasCount", label: "画布数量", extra: "单账号最多可保存的画布个数", unit: "个", max: 999_999_999 },
    { group: "resource", subGroup: "记录条数上限", name: "taskCount", label: "任务历史数量", extra: "单账号最多保留的任务历史条数", unit: "条", max: 999_999_999 },
    { group: "resource", subGroup: "记录条数上限", name: "apiCallLogCount", label: "请求日志数量", extra: "单账号最多保留的上游请求日志条数", unit: "条", max: 999_999_999 },
    { group: "resource", subGroup: "数据容量与清理", name: "structuredDataMB", label: "结构化数据总量", extra: "画布与素材数据上限（不含 Agent 历史）", unit: "MB", max: 999_999 },
    { group: "resource", subGroup: "数据容量与清理", name: "taskDataGB", label: "任务数据总量", extra: "任务历史、结果与请求日志合计容量", unit: "GB", max: 999 },
    { group: "resource", subGroup: "数据容量与清理", name: "recycleBinRetentionDays", label: "回收站自动清理时间", extra: "移入回收站后自动彻底删除的天数，0 表示不自动清理", unit: "天", min: 0, max: 365 },
];

const storageFields: PolicyField[] = [
    { group: "storage", name: "transferTimeoutSeconds", label: "对象存储传输超时", extra: "云端上传、下载、删除与测速的最长等待时间", unit: "秒", min: 10, max: 3_600 },
    {
        group: "storage",
        name: "accessURLTTLSeconds",
        label: "访问地址有效期",
        extra: "浏览器访问资源与公开签名链接有效期（上限 30 天）",
        unit: "秒",
        min: 60,
        max: 2_592_000,
    },
    { group: "storage", name: "providerAccessURLTTLSeconds", label: "厂商访问地址有效期", extra: "外部模型厂商读取平台素材时的签名地址有效期", unit: "秒", min: 300, max: 86_400 },
    { group: "storage", name: "nonSeekableBufferMB", label: "非可寻址上传缓冲", extra: "S3 兼容存储流式上传时的最大内存缓冲", unit: "MB", max: 999 },
    { group: "storage", name: "errorBodyKB", label: "错误响应保留", extra: "对象存储报错时最多保留的诊断正文大小", unit: "KB", max: 1_024 },
];

const concurrencyFields: PolicyField[] = [
    { group: "task", name: "workerConcurrency", label: "Worker 并发", extra: "后台同时消费执行的任务总数上限", unit: "个", max: 999 },
    { group: "task", name: "channelConcurrency", label: "全局渠道并发", extra: "渠道跟随系统策略时采用的默认并发上限", unit: "个", max: 999 },
    { group: "task", name: "activeTaskLimit", label: "账号活动任务", extra: "单账号跨项目同时排队或运行中的任务上限", unit: "个", max: 999 },
];

const timeoutFields: PolicyField[] = [
    { group: "task", name: "imageTimeoutMinutes", label: "图片任务超时", extra: "图片生成进入失败状态前的最长执行时间", unit: "分钟", max: 9_999 },
    { group: "task", name: "textTimeoutMinutes", label: "文本任务超时", extra: "文本任务的最长等待执行时间", unit: "分钟", max: 9_999 },
    { group: "task", name: "audioTimeoutMinutes", label: "音频任务超时", extra: "音频生成任务的最长执行时间", unit: "分钟", max: 9_999 },
    { group: "task", name: "videoTimeoutMinutes", label: "视频任务超时", extra: "视频生成任务的最长执行时间", unit: "分钟", max: 9_999 },
    { group: "task", name: "storyboardTimeoutMinutes", label: "分镜任务超时", extra: "Agent 分镜任务的最长执行时间", unit: "分钟", max: 9_999 },
    { group: "task", name: "defaultTimeoutMinutes", label: "默认任务超时", extra: "未匹配专用类型时使用的最长执行时间", unit: "分钟", max: 9_999 },
];

const agentFields: PolicyField[] = [
    { group: "resource", subGroup: "历史存储池", name: "agentHistoryMB", label: "每账号 Agent 历史容量", extra: "含会话、消息、事件和撤销快照，调低不删旧历史", unit: "MiB", max: 999_999 },
    { group: "resource", subGroup: "历史存储池", name: "agentHistoryGlobalMB", label: "平台 Agent 热历史池", extra: "全站热历史合计上限，超限时优先归档旧终态", unit: "MiB", max: 16_777_216 },
    { group: "task", subGroup: "单步模型限制", name: "agentStepMaxOutputTokens", label: "单步输出上限", extra: "单次模型调用输出上限（含思考），0 表示不限制", unit: "token", min: 0, max: 131_072 },
    { group: "task", subGroup: "单步模型限制", name: "agentStepTimeoutSeconds", label: "单步超时", extra: "单步调用最长等待时间，0 表示沿用文本任务超时", unit: "秒", min: 0, max: 3_600 },
    { group: "task", subGroup: "并发轮次控制", name: "agentMaxSessions", label: "全局执行上限", extra: "平台同时执行的 Agent 轮次上限，新安装默认 8", unit: "个", max: 64 },
    { group: "task", subGroup: "并发轮次控制", name: "agentMaxRunsPerUser", label: "账号进行中对话", extra: "单账号跨项目同时进行的 Agent 轮次上限，默认 5", unit: "个", min: 1, max: 64 },
];

const rateFields: PolicyField[] = [
    { group: "request", subGroup: "内容与生成频率", name: "taskCreatePerMinute", label: "任务创建", extra: "每账号每分钟允许创建的任务次数", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "内容与生成频率", name: "resourceUploadPerMinute", label: "资源上传", extra: "每账号每分钟上传文件的次数上限", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "内容与生成频率", name: "resourceImportPerMinute", label: "资源导入", extra: "每账号每分钟导入远程资源的次数", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "内容与生成频率", name: "assetWritePerMinute", label: "素材写入", extra: "每账号每分钟保存素材的次数", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "内容与生成频率", name: "canvasWritePerMinute", label: "画布写入", extra: "每账号每分钟保存画布的次数", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "注册与登录防护", name: "registerPerHour", label: "账号注册", extra: "每 IP 每小时允许的注册次数，建议 ≥ 30", unit: "次/小时", max: 999_999 },
    { group: "request", subGroup: "注册与登录防护", name: "emailCodePerHour", label: "邮箱验证码", extra: "每 IP 每小时发码次数，建议 ≥ 60", unit: "次/小时", max: 999_999 },
    { group: "request", subGroup: "注册与登录防护", name: "loginIPPerTenMinutes", label: "登录 IP", extra: "同 IP 每 10 分钟最多登录尝试次数", unit: "次/10分钟", max: 999_999 },
    { group: "request", subGroup: "注册与登录防护", name: "loginAccountPerTenMinutes", label: "登录账号组合", extra: "同 IP 与账号每 10 分钟最多登录次数", unit: "次/10分钟", max: 999_999 },
    { group: "request", subGroup: "模型中转频率", name: "systemRelayPerMinute", label: "系统渠道中转", extra: "每账号每分钟使用系统渠道的请求次数", unit: "次/分钟", max: 999_999 },
    { group: "request", subGroup: "模型中转频率", name: "customRelayPerMinute", label: "自定义渠道中转", extra: "每账号每分钟使用自定义渠道的请求次数", unit: "次/分钟", max: 999_999 },
];

const relayFields: PolicyField[] = [
    { group: "request", subGroup: "自定义渠道限制", name: "customRelayConcurrency", label: "自定义渠道并发", extra: "单账号同时进行的自定义渠道请求数", unit: "个", max: 999 },
    { group: "request", subGroup: "自定义渠道限制", name: "customRelayRequestMB", label: "自定义渠道请求体", extra: "转发到自定义上游的单次请求体上限", unit: "MB", max: 999 },
    { group: "request", subGroup: "自定义渠道限制", name: "customRelayResponseMB", label: "自定义渠道响应体", extra: "自定义上游 JSON 与流式响应的读取上限", unit: "MB", max: 999 },
    { group: "request", subGroup: "自定义渠道限制", name: "customRelayTimeoutMinutes", label: "自定义渠道超时", extra: "自定义渠道连接与响应的最长等待时间", unit: "分钟", max: 9_999 },
    { group: "request", subGroup: "系统渠道限制", name: "systemRelayRequestMB", label: "系统渠道请求体", extra: "转发到系统渠道的单次请求体上限", unit: "MB", max: 999 },
    { group: "request", subGroup: "系统渠道限制", name: "systemRelayResponseMB", label: "系统渠道响应体", extra: "系统渠道上游响应的最大读取上限", unit: "MB", max: 999 },
    { group: "request", subGroup: "故障熔断保护", name: "channelCircuitFailureCount", label: "熔断失败次数", extra: "1 分钟内连续失败达到该次数后开启熔断", unit: "次", max: 999 },
    { group: "request", subGroup: "故障熔断保护", name: "channelCircuitOpenSeconds", label: "熔断持续时间", extra: "渠道熔断打开后暂停接收请求的时长", unit: "秒", max: 86_400 },
];

const DEFAULT_SECTION_ID = "policy-resource";

const policySections: PolicySectionDefinition[] = [
    { id: "policy-resource", title: "资源与账号配额", shortTitle: "资源配额", description: "单文件上传大小、账号容量与记录条数上限", fields: resourceFields },
    { id: "policy-storage", title: "对象存储运行时", shortTitle: "对象存储", description: "云端文件传输超时、签名有效期与上传缓冲", fields: storageFields, hotReload: true },
    { id: "policy-concurrency", title: "任务与并发", shortTitle: "任务并发", description: "后台任务消费、渠道调度与单账号活动任务上限", fields: concurrencyFields, hotReload: true },
    { id: "policy-timeout", title: "任务超时", shortTitle: "任务超时", description: "图片、视频、音频、文本与分镜最长等待时间", fields: timeoutFields },
    { id: "policy-agent", title: "画布 Agent", shortTitle: "画布 Agent", description: "历史容量池、并发轮次与单步输出超时控制", fields: agentFields, hotReload: true },
    { id: "policy-rate", title: "业务频控", shortTitle: "业务频控", description: "账号与 IP 维度的固定窗口请求频率限制", fields: rateFields },
    { id: "policy-relay", title: "渠道中转与熔断", shortTitle: "中转与熔断", description: "请求与响应体积限制、超时等待及故障熔断保护", fields: relayFields },
];

const allPolicyFields = policySections.flatMap((section) => section.fields);
const sectionIdByFieldKey = new Map(policySections.flatMap((section) => section.fields.map((field) => [fieldKey(field), section.id] as const)));

export default function RuntimePolicySettingsPage() {
    const { message, modal } = App.useApp();
    const { references } = useAdminContext();
    const [savedSetting, setSavedSetting] = useState<RuntimePolicySetting | null>(null);
    const [draft, setDraft] = useState<RuntimePolicyDraft | null>(null);
    const [activeSectionId, setActiveSectionId] = useState<string>(DEFAULT_SECTION_ID);
    const [keyword, setKeyword] = useState("");
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [resetting, setResetting] = useState(false);
    const [presetLoading, setPresetLoading] = useState(false);
    const [loadError, setLoadError] = useState("");
    const [saveError, setSaveError] = useState("");
    const [form] = Form.useForm<RuntimePolicyDraft>();
    const requestVersionRef = useRef(0);
    const formReadyRef = useRef(false);
    const navigationConfirmOpenRef = useRef(false);
    const userNameById = useMemo(() => new Map((references.users ?? []).map((user) => [user.id, user.displayName || user.username])), [references.users]);

    const load = useCallback(async () => {
        const requestVersion = ++requestVersionRef.current;
        setLoading(true);
        setLoadError("");
        try {
            const result = await getAdminRuntimePolicySetting();
            const value = parseRuntimePolicySetting(result.setting);
            if (requestVersion !== requestVersionRef.current) return;
            const nextDraft = toPolicyDraft(value);
            setSavedSetting(value);
            setDraft(nextDraft);
            if (formReadyRef.current) form.setFieldsValue(nextDraft);
            setSaveError("");
        } catch (error) {
            if (requestVersion !== requestVersionRef.current) return;
            setLoadError(error instanceof Error ? error.message : "读取资源与策略失败");
        } finally {
            if (requestVersion === requestVersionRef.current) {
                setLoading(false);
            }
        }
    }, [form]);

    useEffect(() => {
        void load();
        return () => {
            requestVersionRef.current += 1;
        };
    }, [load]);

    useEffect(() => {
        if (draft) formReadyRef.current = true;
    }, [draft]);

    const dirtyKeySet = useMemo(() => {
        const keys = new Set<string>();
        if (!savedSetting || !draft) return keys;
        for (const field of allPolicyFields) {
            if (readPolicyValue(savedSetting, field) !== readPolicyValue(draft, field)) {
                keys.add(fieldKey(field));
            }
        }
        return keys;
    }, [draft, savedSetting]);

    const dirtyCount = dirtyKeySet.size;
    const dirty = dirtyCount > 0;
    const busy = loading || saving || resetting || presetLoading;
    const blocker = useBlocker(dirty && !saving && !resetting);

    useEffect(() => {
        const beforeUnload = (event: BeforeUnloadEvent) => {
            if (!dirty || saving || resetting) return;
            event.preventDefault();
        };
        window.addEventListener("beforeunload", beforeUnload);
        return () => window.removeEventListener("beforeunload", beforeUnload);
    }, [dirty, resetting, saving]);

    useEffect(() => {
        if (blocker.state !== "blocked" || navigationConfirmOpenRef.current) return;
        navigationConfirmOpenRef.current = true;
        modal.confirm({
            title: "放弃资源与策略调整？",
            content: `当前有 ${dirtyCount} 项调整尚未保存，离开后暂存内容会丢失。`,
            okText: "放弃并离开",
            cancelText: "继续编辑",
            okButtonProps: { danger: true },
            onOk: () => {
                navigationConfirmOpenRef.current = false;
                blocker.proceed();
            },
            onCancel: () => {
                navigationConfirmOpenRef.current = false;
                blocker.reset();
            },
        });
    }, [blocker, dirtyCount, modal]);

    const resetDraft = () => {
        if (!savedSetting || busy) return;
        const nextDraft = toPolicyDraft(savedSetting);
        form.setFieldsValue(nextDraft);
        setDraft(nextDraft);
        setSaveError("");
        message.info("已撤销本页尚未保存的调整");
    };

    const requestSelfMode = () => {
        modal.confirm({
            rootClassName: "admin-modal-root",
            width: 520,
            icon: <AlertTriangle className="size-5" aria-hidden="true" />,
            title: "填入自用模式预设？",
            content: (
                <div className="space-y-1.5 text-sm">
                    <p>这会把全部 42 项配额、并发、频控和超时填到允许范围的高值，并把熔断等待缩短到 1 秒。</p>
                    <p>{dirty ? `当前 ${dirtyCount} 项暂存调整会被覆盖。` : "只会填入本页草稿，点击「保存更改」后才会生效。"}</p>
                </div>
            ),
            okText: "填入草稿",
            cancelText: "取消",
            onOk: async () => {
                setPresetLoading(true);
                try {
                    const result = await getAdminSelfUseRuntimePolicy();
                    const value = parseRuntimePolicySetting(result.setting);
                    const nextDraft = toPolicyDraft(value);
                    form.setFieldsValue(nextDraft);
                    setDraft(nextDraft);
                    setSaveError("");
                    message.info("已填入自用模式预设，点击「保存更改」后生效");
                } catch (error) {
                    const errorMessage = error instanceof Error ? error.message : "读取自用模式失败";
                    message.error(errorMessage);
                    throw error;
                } finally {
                    setPresetLoading(false);
                }
            },
        });
    };

    const requestFactoryReset = () => {
        if (!savedSetting || resetting) return;
        modal.confirm({
            rootClassName: "admin-modal-root",
            width: 520,
            icon: <AlertTriangle className="size-5" aria-hidden="true" />,
            title: "恢复全部出厂默认策略？",
            content: (
                <div className="space-y-1.5 text-sm">
                    <p>确认后会清除管理员保存的自定义策略，全部 42 项立即恢复系统默认值。</p>
                    {dirty ? <p>当前 {dirtyCount} 项未保存调整也会一并丢弃。</p> : null}
                </div>
            ),
            okText: "恢复出厂默认",
            cancelText: "取消",
            okButtonProps: { danger: true },
            onOk: async () => {
                setResetting(true);
                setSaveError("");
                try {
                    const result = await resetAdminRuntimePolicySetting();
                    const value = parseRuntimePolicySetting(result.setting);
                    if (value.configured) throw new Error("服务端未确认已恢复系统默认策略，请刷新后核对");
                    const nextDraft = toPolicyDraft(value);
                    setSavedSetting(value);
                    setDraft(nextDraft);
                    form.setFieldsValue(nextDraft);
                    void refreshGlobalConfigBootstrap();
                    message.success("已恢复出厂默认配置并即时生效");
                } catch (error) {
                    const errorMessage = error instanceof Error ? error.message : "恢复出厂默认失败";
                    setSaveError(`${errorMessage}。未自动重试，请刷新后核对。`);
                    message.error(errorMessage);
                    throw error;
                } finally {
                    setResetting(false);
                }
            },
        });
    };

    const save = async () => {
        if (!draft || !savedSetting || !dirty || busy) return;
        let values: RuntimePolicyDraft;
        try {
            values = await form.validateFields();
        } catch {
            const invalidField = form.getFieldsError().find((item) => item.errors.length);
            if (invalidField) {
                const targetSectionId = findSectionIdForNamePath(invalidField.name) || DEFAULT_SECTION_ID;
                setActiveSectionId(targetSectionId);
                setKeyword("");
                window.requestAnimationFrame(() => {
                    window.requestAnimationFrame(() => form.scrollToField(invalidField.name, { block: "center", focus: true }));
                });
            }
            return;
        }
        const expected = toPolicyDraft(values);
        const relationshipError = validatePolicyRelationships(expected);
        if (relationshipError) {
            setSaveError(relationshipError.message);
            setActiveSectionId(findSectionIdForNamePath(relationshipError.field) || DEFAULT_SECTION_ID);
            setKeyword("");
            window.requestAnimationFrame(() => {
                window.requestAnimationFrame(() => form.scrollToField(relationshipError.field, { behavior: "smooth", block: "center", focus: true }));
            });
            return;
        }
        setSaving(true);
        setSaveError("");
        try {
            const result = await updateAdminRuntimePolicySetting(expected);
            const value = parseRuntimePolicySetting(result.setting);
            if (!samePolicy(value, expected)) throw new Error("服务端返回的策略与本次保存内容不一致，请刷新后核对");
            const nextDraft = toPolicyDraft(value);
            setSavedSetting(value);
            setDraft(nextDraft);
            form.setFieldsValue(nextDraft);
            void refreshGlobalConfigBootstrap();
            message.success("资源与策略已保存并即时生效");
        } catch (error) {
            const errorMessage = error instanceof Error ? error.message : "保存资源与策略失败";
            setSaveError(`${errorMessage}。未自动重试，请重新核对后再保存。`);
            message.error(errorMessage);
        } finally {
            setSaving(false);
        }
    };

    const normalizedKeyword = keyword.trim().toLowerCase();
    const isSearching = Boolean(normalizedKeyword);

    const fieldMatchesKeyword = useCallback(
        (field: PolicyField, section: PolicySectionDefinition) => {
            if (!normalizedKeyword) return true;
            return `${field.label} ${field.extra} ${field.unit} ${field.subGroup || ""} ${section.title} ${section.shortTitle}`.toLowerCase().includes(normalizedKeyword);
        },
        [normalizedKeyword],
    );

    const visibleFieldCount = useMemo(() => {
        let count = 0;
        for (const section of policySections) {
            if (!isSearching && section.id !== activeSectionId) continue;
            for (const field of section.fields) {
                if (fieldMatchesKeyword(field, section)) count += 1;
            }
        }
        return count;
    }, [activeSectionId, fieldMatchesKeyword, isSearching]);

    const tabItems = useMemo(
        () =>
            policySections.map((section) => ({
                key: section.id,
                label: section.shortTitle,
                dirtyCount: section.fields.filter((field) => dirtyKeySet.has(fieldKey(field))).length,
            })),
        [dirtyKeySet],
    );

    const updateActor = savedSetting?.updatedBy ? userNameById.get(savedSetting.updatedBy) || savedSetting.updatedBy : "";
    const updateDetail = savedSetting?.configured
        ? `管理员配置 · 更新于 ${formatTime(savedSetting.updatedAt)}${updateActor ? `（${updateActor}）` : ""}`
        : "当前使用系统默认策略，尚未由管理员自定义保存";

    const sectionNavigation =
        draft && savedSetting ? (
            <AdminSettingsTabs
                items={tabItems}
                activeKey={activeSectionId}
                ariaLabel="资源与策略分组"
                onChange={(nextId) => {
                    setActiveSectionId(nextId);
                    if (keyword) setKeyword("");
                }}
                rightSlot={<AdminSettingsSearchInput value={keyword} onChange={setKeyword} placeholder="搜索全部 42 项配置…" ariaLabel="搜索策略配置项" />}
            />
        ) : undefined;

    return (
        <AdminSettingsPage
            title="资源与策略"
            navigation={sectionNavigation}
            dirty={dirty}
            saving={saving}
            loading={loading}
            loaded={Boolean(draft && savedSetting)}
            loadError={loadError}
            onRetry={() => void load()}
            onReset={resetDraft}
            onSave={() => void save()}
            extraActions={
                draft && savedSetting ? (
                    <>
                        <button type="button" className="admin-nova-btn" disabled={busy} onClick={requestSelfMode}>
                            {presetLoading ? <Loader2 className="size-3.5 animate-spin" strokeWidth={1.75} aria-hidden="true" /> : <InfinityIcon className="size-3.5" strokeWidth={1.75} aria-hidden="true" />}
                            自用预设
                        </button>
                        {savedSetting.configured ? (
                            <button type="button" className="admin-nova-btn" disabled={busy} onClick={requestFactoryReset}>
                                {resetting ? <Loader2 className="size-3.5 animate-spin" strokeWidth={1.75} aria-hidden="true" /> : <History className="size-3.5" strokeWidth={1.75} aria-hidden="true" />}
                                恢复出厂默认
                            </button>
                        ) : null}
                    </>
                ) : null
            }
        >
            {saveError ? (
                <div className="admin-nova-alert" role="alert">
                    <div className="flex items-start gap-2.5">
                        <CircleAlert className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
                        <span>{saveError}</span>
                    </div>
                    <button type="button" className="admin-nova-btn is-ghost shrink-0" aria-label="关闭错误提示" onClick={() => setSaveError("")}>
                        <X className="size-3.5" aria-hidden="true" />
                    </button>
                </div>
            ) : null}

            {draft && savedSetting ? (
                <div>
                    {isSearching ? (
                        <div className="rp-nova-search-banner" aria-live="polite">
                            <span>
                                已在全部 {policySections.length} 个分组中匹配到 {visibleFieldCount} 项配置
                            </span>
                            <button type="button" className="admin-nova-btn is-ghost" onClick={() => setKeyword("")}>
                                清空搜索
                            </button>
                        </div>
                    ) : null}

                    <Form
                        form={form}
                        className="rp-nova-form"
                        initialValues={draft}
                        layout="vertical"
                        requiredMark={false}
                        disabled={busy}
                        onValuesChange={(_, values) => {
                            setDraft(mergePolicyDraft(savedSetting, values));
                            setSaveError("");
                        }}
                    >
                        {policySections.map((section) => {
                            const matchedFields = section.fields.filter((field) => fieldMatchesKeyword(field, section));
                            const sectionHidden = isSearching ? matchedFields.length === 0 : activeSectionId !== section.id;
                            const groups = groupFieldsBySubGroup(section);
                            return (
                                <div key={section.id} id={section.id} hidden={sectionHidden}>
                                    {isSearching || section.hotReload ? (
                                        <div className="rp-nova-section-meta">
                                            {isSearching ? <span className="rp-nova-section-tag">{section.title}</span> : null}
                                            {section.hotReload ? <AdminStatusBadge label="保存后热更新" tone="info" /> : null}
                                        </div>
                                    ) : null}

                                    {groups.map((group) => {
                                        const groupHidden = isSearching && group.fields.every((field) => !fieldMatchesKeyword(field, section));
                                        return (
                                            <section key={group.title || section.id} className="rp-nova-subgroup" hidden={groupHidden}>
                                                {group.title ? <h3 className="rp-nova-subgroup-title">{group.title}</h3> : null}
                                                <div className="rp-nova-grid">
                                                    {group.fields.map((field) => {
                                                        const key = fieldKey(field);
                                                        const inputId = `admin-runtime-policy-${field.group}-${field.name}`;
                                                        const min = field.min ?? 1;
                                                        const isDirty = dirtyKeySet.has(key);
                                                        const savedValue = readPolicyValue(savedSetting, field);
                                                        const hidden = isSearching && !fieldMatchesKeyword(field, section);
                                                        return (
                                                            <div key={key} className={`rp-nova-field ${isDirty ? "is-dirty" : ""}`} hidden={hidden}>
                                                                <div className="rp-nova-setting-title-row">
                                                                    <label htmlFor={inputId} className="rp-nova-setting-label">
                                                                        {field.label}
                                                                    </label>
                                                                    {isDirty ? <span className="rp-nova-field-orig">原值 {formatNumber(savedValue)}</span> : null}
                                                                </div>
                                                                <Form.Item
                                                                    className="rp-nova-control-item"
                                                                    name={[field.group, field.name]}
                                                                    rules={[
                                                                        { required: true, message: `请填写${field.label}` },
                                                                        { type: "number", min, max: field.max, message: `须为 ${min}-${field.max} 的整数` },
                                                                    ]}
                                                                >
                                                                    <PolicyUnitNumberInput id={inputId} min={min} max={field.max} unit={field.unit} label={field.label} disabled={busy} />
                                                                </Form.Item>
                                                                <p className="rp-nova-setting-desc">{field.extra}</p>
                                                            </div>
                                                        );
                                                    })}
                                                </div>
                                            </section>
                                        );
                                    })}
                                </div>
                            );
                        })}

                        {isSearching && visibleFieldCount === 0 ? (
                            <div className="rp-nova-empty">
                                <span>没有找到包含「{keyword.trim()}」的配置项</span>
                                <button type="button" className="admin-nova-btn" onClick={() => setKeyword("")}>
                                    清空搜索
                                </button>
                            </div>
                        ) : null}
                    </Form>

                    <div className="rp-nova-footer">
                        <span>{updateDetail}</span>
                        <span>共 {allPolicyFields.length} 项策略，全部修改统一通过右上角「保存更改」生效</span>
                    </div>
                </div>
            ) : null}
        </AdminSettingsPage>
    );
}

function PolicyUnitNumberInput({
    id,
    min,
    max,
    unit,
    label,
    disabled,
    value,
    onChange,
}: {
    id: string;
    min: number;
    max: number;
    unit: string;
    label: string;
    disabled?: boolean;
    value?: number | null;
    onChange?: (next: number | null) => void;
}) {
    return (
        <div className="rp-nova-unit-box">
            <InputNumber id={id} min={min} max={max} precision={0} value={value} disabled={disabled} aria-label={label} controls={false} onChange={(next) => onChange?.(typeof next === "number" ? next : null)} />
            <span className="rp-nova-unit-suffix" aria-hidden="true">
                {unit}
            </span>
        </div>
    );
}

function fieldKey(field: Pick<PolicyField, "group" | "name">) {
    return `${field.group}.${field.name}`;
}

function findSectionIdForNamePath(namePath: (string | number)[]) {
    if (namePath.length < 2) return undefined;
    return sectionIdByFieldKey.get(`${namePath[0]}.${namePath[1]}`);
}

function groupFieldsBySubGroup(section: PolicySectionDefinition) {
    const groups: { title: string; fields: PolicyField[] }[] = [];
    for (const field of section.fields) {
        const title = field.subGroup || "";
        const last = groups[groups.length - 1];
        if (last && last.title === title) {
            last.fields.push(field);
        } else {
            groups.push({ title, fields: [field] });
        }
    }
    return groups;
}

function toPolicyDraft(value: RuntimePolicyDraft): RuntimePolicyDraft {
    return { resource: { ...value.resource }, storage: { ...value.storage }, task: { ...value.task }, request: { ...value.request } };
}

function mergePolicyDraft(base: RuntimePolicyDraft, partial: Partial<RuntimePolicyDraft>): RuntimePolicyDraft {
    return {
        resource: { ...base.resource, ...(partial.resource ?? {}) },
        storage: { ...base.storage, ...(partial.storage ?? {}) },
        task: { ...base.task, ...(partial.task ?? {}) },
        request: { ...base.request, ...(partial.request ?? {}) },
    };
}

function readPolicyValue(value: RuntimePolicyDraft, field: PolicyField) {
    return Number((value[field.group] as unknown as Record<string, unknown>)?.[field.name]);
}

function readDraftNumber(value: RuntimePolicyDraft, group: PolicyGroup, name: string) {
    return Number((value[group] as unknown as Record<string, unknown>)?.[name]);
}

function samePolicy(left: RuntimePolicyDraft, right: RuntimePolicyDraft) {
    return allPolicyFields.every((field) => readPolicyValue(left, field) === readPolicyValue(right, field));
}

function parseRuntimePolicySetting(value: RuntimePolicySetting): RuntimePolicySetting {
    if (!value || typeof value !== "object") throw new Error("服务端返回的资源与策略格式无效");
    for (const field of allPolicyFields) {
        const fieldValue = readPolicyValue(value, field);
        const min = field.min ?? 1;
        if (!Number.isInteger(fieldValue) || fieldValue < min || fieldValue > field.max) throw new Error(`服务端返回的“${field.label}”无效`);
    }
    if (typeof value.configured !== "boolean") throw new Error("服务端未返回有效的配置来源状态");
    return value;
}

function validatePolicyRelationships(value: RuntimePolicyDraft): { message: string; field: [PolicyGroup, string] } | null {
    const accountCapacityMB = readDraftNumber(value, "resource", "storedFileGB") * 1024;
    const oversized = resourceFields.slice(0, 3).find((field) => readPolicyValue(value, field) > accountCapacityMB);
    return oversized ? { message: `${oversized.label}不能大于账号文件总量`, field: ["resource", oversized.name] } : null;
}

function formatNumber(value: number) {
    return Number.isFinite(value) ? new Intl.NumberFormat("zh-CN").format(value) : "--";
}

function formatTime(value?: string) {
    if (!value) return "--";
    const time = new Date(value);
    if (!Number.isFinite(time.getTime()) || time.getUTCFullYear() <= 1) return "--";
    return time.toLocaleString("zh-CN", { hour12: false });
}
