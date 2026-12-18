import { useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Form, Input } from "antd";
import type { ColumnsType } from "antd/es/table";
import { Ban, ExternalLink, Eye, Link2, RefreshCw, Search, TicketCheck } from "lucide-react";

import { PaginationBar } from "@/pages/admin/components/admin-ui";
import { formatCredits } from "@/constant/credits";
import { formatStorageCapacity, formatStorageDuration } from "@/lib/account-storage-usage";
import { useDebouncedValue } from "@/hooks/use-debounced-value";
import { Switch } from "@/pages/admin/ui/controls";
import { getAdminAppearance, updateAdminAppearance, type AdminAppearance } from "@/services/api/appearance";
import { getAdminFeatureAvailability, updateAdminFeatureAvailability } from "@/services/api/auth";
import { listAdminTopupProducts, type TopupProduct } from "@/services/api/payments";
import { ApiError } from "@/services/api/request";
import { listAdminUserGroups, type UserGroup } from "@/services/api/user-groups";
import { refreshGlobalConfigBootstrap } from "@/stores/use-global-config-store";
import { useUserStore, type FeatureAvailability } from "@/stores/use-user-store";
import {
    createAdminRedeemBatch,
    disableAdminRedeemBatch,
    listAdminRedeemBatches,
    normalizeRedeemKind,
    redeemCapabilityLabel,
    redeemKindLabel,
    type AdminRedeemCode,
    type RedeemAllowedCapability,
    type RedeemBatch,
    type RedeemKind,
} from "@/services/api/wallet";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { AdminDataTable, AdminRowActions, AdminStatusBadge, AdminTableEmpty, type AdminStatusTone } from "./admin-ui";
import { Select } from "@/components/ui/base/select";
import { AdminFieldTag, AdminRecordCell, AdminRecordTime } from "../ui/record";
import { BatchStatusDistribution, CreateRedeemBatchDrawer, GeneratedCodesModal, RedeemBatchCodesDrawer } from "./redemption-codes-modals";

export const MICRO_CREDITS_PER_CREDIT = 1_000_000;
export const BYTES_PER_GB = 1024 * 1024 * 1024;
export const BYTES_PER_TB = BYTES_PER_GB * 1024;

export type RedeemFormValues = {
    kind?: RedeemKind;
    amount?: number | null;
    storageValue?: number | null;
    storageUnit?: "GB" | "TB";
    storageDurationMode?: "permanent" | "days";
    storageDurationDays?: number | null;
    membershipGroup?: string;
    membershipDays?: number | null;
    membershipBonusCredits?: number | null;
    count?: number | null;
    note?: string;
    onePerUser?: boolean;
    allowedCapability?: RedeemAllowedCapability;
    expiresAt?: string;
};

export type PendingRedeemBatch = {
    kind: RedeemKind;
    amountMicrocredits: number;
    storageBytes: number;
    storageDurationDays: number;
    membershipGroup: string;
    membershipGroupName?: string;
    membershipDays: number;
    count: number;
    totalMicrocredits: number;
    note?: string;
    onePerUser: boolean;
    allowedCapability: RedeemAllowedCapability;
    expiresAt?: string;
};

type BatchValidity = "all" | "active" | "expired";
export type DetailStatus = "all" | "available" | "redeemed" | "expired" | "disabled";

export const DEFAULT_CREATE_VALUES: RedeemFormValues = {
    kind: "credits",
    amount: 10,
    storageValue: 100,
    storageUnit: "GB",
    storageDurationMode: "days",
    storageDurationDays: 30,
    membershipDays: 30,
    membershipBonusCredits: 0,
    count: 10,
    onePerUser: false,
    allowedCapability: "",
};

export const GENERATED_PREVIEW_LIMIT = 200;
export const DETAIL_STATUS_LABELS: Record<DetailStatus, string> = {
    all: "全部状态",
    available: "可用",
    redeemed: "已核销",
    expired: "已过期",
    disabled: "已禁用",
};

export function formatRedeemRewardSummary(target: Pick<RedeemBatch, "kind" | "amountMicrocredits" | "storageBytes" | "storageDurationDays" | "membershipGroup" | "membershipDays">, groupNameByCode?: Map<string, string>): string {
    const kind = normalizeRedeemKind(target.kind);
    if (kind === "storage") {
        const capacity = target.storageBytes && target.storageBytes > 0 ? `+${formatStorageCapacity(target.storageBytes)}` : "--";
        const duration = target.storageDurationDays && target.storageDurationDays > 0 ? formatStorageDuration(target.storageDurationDays) : "永久";
        return `${capacity} · ${duration}`;
    }
    if (kind === "membership") {
        const groupLabel = (target.membershipGroup && groupNameByCode?.get(target.membershipGroup)) || target.membershipGroup || "会员组";
        const daysLabel = target.membershipDays && target.membershipDays > 0 ? `${target.membershipDays} 天` : "--";
        const bonus = target.amountMicrocredits > 0 ? `（赠 ${formatCredits(target.amountMicrocredits)} 积分）` : "";
        return `${groupLabel} · ${daysLabel}${bonus}`;
    }
    return `${formatCredits(target.amountMicrocredits)} 积分`;
}

export function renderRedeemKindBadge(kind?: string) {
    const resolved = normalizeRedeemKind(kind);
    const tone: AdminStatusTone = resolved === "storage" ? "info" : resolved === "membership" ? "warning" : "neutral";
    return <AdminStatusBadge label={redeemKindLabel(resolved)} tone={tone} />;
}

export default function RedemptionCodesPanel({ createOpen, onCreateOpenChange, onCreateBlockedChange }: { createOpen: boolean; onCreateOpenChange: (open: boolean) => void; onCreateBlockedChange: (blocked: boolean) => void }) {
    const { message } = App.useApp();
    const setPublicAppearance = useAppearanceStore((state) => state.setAppearance);
    const [batches, setBatches] = useState<RedeemBatch[]>([]);
    const [generatedCodes, setGeneratedCodes] = useState<string[]>([]);
    const [generatedBatchId, setGeneratedBatchId] = useState("");
    const [selectedBatch, setSelectedBatch] = useState<RedeemBatch | null>(null);
    const [pendingCreate, setPendingCreate] = useState<PendingRedeemBatch | null>(null);
    const [loading, setLoading] = useState(true);
    const [listError, setListError] = useState("");
    const [uncertainCreateNotice, setUncertainCreateNotice] = useState("");
    const [creating, setCreating] = useState(false);
    const [disablingBatchIds, setDisablingBatchIds] = useState<Set<string>>(() => new Set());
    const [keyword, setKeyword] = useState("");
    const debouncedKeyword = useDebouncedValue(keyword);
    const [validity, setValidity] = useState<BatchValidity>("all");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(20);
    const [total, setTotal] = useState(0);
    const [userGroups, setUserGroups] = useState<UserGroup[]>([]);
    const [topupProducts, setTopupProducts] = useState<TopupProduct[]>([]);
    const [appearanceSetting, setAppearanceSetting] = useState<AdminAppearance | null>(null);
    const [purchaseUrlDraft, setPurchaseUrlDraft] = useState("");
    const [savingPurchaseUrl, setSavingPurchaseUrl] = useState(false);
    const [featureSetting, setFeatureSetting] = useState<FeatureAvailability | null>(null);
    const [togglingRedeemShop, setTogglingRedeemShop] = useState(false);
    const setGlobalFeatures = useUserStore((state) => state.setFeatures);
    const [form] = Form.useForm<RedeemFormValues>();
    const listRequestRef = useRef(0);
    const createInFlightRef = useRef(false);
    const batchMutationsRef = useRef(new Set<string>());
    const watchedAmount = Form.useWatch("amount", form);
    const watchedCount = Form.useWatch("count", form);

    const groupNameByCode = useMemo(() => new Map(userGroups.map((group) => [group.code, group.name])), [userGroups]);

    const draftTotal = useMemo(() => {
        const amount = Number(watchedAmount);
        const count = Number(watchedCount);
        if (!Number.isFinite(amount) || amount <= 0 || !Number.isInteger(count) || count <= 0) return null;
        const amountMicrocredits = Math.round(amount * MICRO_CREDITS_PER_CREDIT);
        const totalMicrocredits = amountMicrocredits * count;
        return Number.isSafeInteger(amountMicrocredits) && Number.isSafeInteger(totalMicrocredits) ? totalMicrocredits : null;
    }, [watchedAmount, watchedCount]);

    const reload = async (targetPage = page, targetPageSize = pageSize, queryOverride?: { keyword?: string; validity?: BatchValidity }) => {
        const requestId = ++listRequestRef.current;
        const queryKeyword = (queryOverride?.keyword ?? debouncedKeyword).trim();
        const queryValidity = queryOverride?.validity ?? validity;
        setLoading(true);
        setListError("");
        setBatches([]);
        setTotal(0);
        try {
            const result = await listAdminRedeemBatches({
                keyword: queryKeyword || undefined,
                validity: queryValidity === "all" ? undefined : queryValidity,
                page: targetPage,
                pageSize: targetPageSize,
            });
            if (requestId !== listRequestRef.current) return false;
            const lastPage = Math.max(1, Math.ceil(result.total / targetPageSize));
            if (targetPage > lastPage) {
                setPage(lastPage);
                return true;
            }
            setBatches(result.batches);
            setTotal(result.total);
            return true;
        } catch (error) {
            if (requestId === listRequestRef.current) {
                const detail = error instanceof Error ? error.message : "读取兑换码批次失败";
                setListError(detail);
                message.error(detail);
            }
            return false;
        } finally {
            if (requestId === listRequestRef.current) setLoading(false);
        }
    };

    // 加载用户组（用于回显会员组名称与新建会员卡）、发卡购买链接与前台显示开关。
    useEffect(() => {
        let active = true;
        void Promise.allSettled([listAdminUserGroups(), getAdminAppearance(), listAdminTopupProducts(), getAdminFeatureAvailability()]).then(([groupsRes, appearanceRes, productsRes, featuresRes]) => {
            if (!active) return;
            if (groupsRes.status === "fulfilled") setUserGroups(groupsRes.value.groups || []);
            if (appearanceRes.status === "fulfilled") {
                setAppearanceSetting(appearanceRes.value);
                setPurchaseUrlDraft(appearanceRes.value.redeemPurchaseUrl || "");
            }
            if (productsRes.status === "fulfilled") setTopupProducts(productsRes.value.products || []);
            if (featuresRes.status === "fulfilled") setFeatureSetting(featuresRes.value.features);
        });
        return () => {
            active = false;
        };
    }, []);

    const toggleRedeemShopVisible = async (checked: boolean) => {
        if (togglingRedeemShop) return;
        setTogglingRedeemShop(true);
        try {
            const updatedRes = await updateAdminFeatureAvailability({ redeemShopEnabled: checked });
            setFeatureSetting(updatedRes.features);
            setGlobalFeatures(updatedRes.features);
            void refreshGlobalConfigBootstrap();
            message.success(checked ? "已开启「兑换」页下方的联动小铺发卡购买区" : "已隐藏「兑换」页下方的发卡购买区（链接与兑换码功能已保留）");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "切换联动小铺前台开关失败");
        } finally {
            setTogglingRedeemShop(false);
        }
    };

    useEffect(() => {
        if (createOpen) {
            form.setFieldsValue({
                ...DEFAULT_CREATE_VALUES,
                membershipGroup: userGroups.find((group) => group.code !== "default")?.code || userGroups[0]?.code || undefined,
            });
        }
    }, [createOpen, form, userGroups]);

    useEffect(() => {
        void reload(page, pageSize);
    }, [debouncedKeyword, validity, page, pageSize]);

    const savePurchaseUrl = async () => {
        const trimmed = purchaseUrlDraft.trim();
        if (trimmed) {
            try {
                const parsed = new URL(trimmed);
                if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
                    message.error("发卡购买链接必须以 http:// 或 https:// 开头");
                    return;
                }
            } catch {
                message.error("请输入有效的发卡购买网址，例如 https://wzyp.cn/shop/9FSLSKTX");
                return;
            }
        }
        setSavingPurchaseUrl(true);
        try {
            const current = appearanceSetting || (await getAdminAppearance());
            const updated = await updateAdminAppearance({
                brandName: current.brandName,
                brandSlug: current.brandSlug,
                authHeroTitle: current.authHeroTitle,
                authHeroDescription: current.authHeroDescription,
                logoResourceId: current.logoResourceId,
                darkLogoResourceId: current.darkLogoResourceId,
                logoFrameEnabled: current.logoFrameEnabled,
                authVideoResourceId: current.authVideoResourceId,
                authVideoPosterResourceId: current.authVideoPosterResourceId,
                authVideoAutoplay: current.authVideoAutoplay,
                skinId: current.skinId,
                skinThemes: current.skinThemes,
                modalStyle: current.modalStyle,
                seoTitle: current.seoTitle,
                seoDescription: current.seoDescription,
                seoKeywords: current.seoKeywords,
                footerCopyright: current.footerCopyright,
                icpFilingEnabled: current.icpFilingEnabled,
                icpFilingNumber: current.icpFilingNumber,
                redeemPurchaseUrl: trimmed,
                updates: current.updates,
                canvas: current.canvas,
            });
            setAppearanceSetting(updated);
            setPurchaseUrlDraft(updated.redeemPurchaseUrl || "");
            if (updated.public) setPublicAppearance(updated.public);
            message.success(trimmed ? "内置发卡购买链接已保存并同步到全站兑换中心" : "已清空发卡购买链接");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存购买链接失败");
        } finally {
            setSavingPurchaseUrl(false);
        }
    };

    const closeCreateDrawer = () => {
        if (creating || pendingCreate) return;
        form.resetFields();
        onCreateOpenChange(false);
    };

    const previewCreate = (values: RedeemFormValues) => {
        const kind = normalizeRedeemKind(values.kind);
        const count = Number(values.count);
        if (!Number.isInteger(count) || count < 1 || count > 5000) {
            message.error("生成数量必须是 1–5000 之间的整数");
            return;
        }
        let expiresAt: string | undefined;
        if (values.expiresAt) {
            const timestamp = new Date(values.expiresAt);
            if (Number.isNaN(timestamp.getTime()) || timestamp.getTime() <= Date.now()) {
                form.setFields([{ name: "expiresAt", errors: ["过期时间必须晚于当前时间"] }]);
                return;
            }
            expiresAt = timestamp.toISOString();
        }

        let amountMicrocredits = 0;
        let storageBytes = 0;
        let storageDurationDays = 0;
        let membershipGroup = "";
        let membershipDays = 0;
        let allowedCapability: RedeemAllowedCapability = "";

        if (kind === "storage") {
            const rawSize = Number(values.storageValue);
            const multiplier = values.storageUnit === "TB" ? BYTES_PER_TB : BYTES_PER_GB;
            storageBytes = Math.round(rawSize * multiplier);
            if (!Number.isFinite(rawSize) || rawSize <= 0 || !Number.isSafeInteger(storageBytes) || storageBytes <= 0) {
                message.error("请输入有效的存储扩容大小");
                return;
            }
            if (values.storageDurationMode === "days") {
                const days = Number(values.storageDurationDays);
                if (!Number.isInteger(days) || days < 1 || days > 3650) {
                    message.error("存储有效天数需为 1–3650 的整数");
                    return;
                }
                storageDurationDays = days;
            } else {
                storageDurationDays = 0;
            }
        } else if (kind === "membership") {
            membershipGroup = String(values.membershipGroup || "").trim();
            if (!membershipGroup) {
                message.error("请选择会员卡绑定的用户组");
                return;
            }
            membershipDays = Number(values.membershipDays);
            if (!Number.isInteger(membershipDays) || membershipDays < 1 || membershipDays > 3650) {
                message.error("会员卡天数需为 1–3650 的整数");
                return;
            }
            const bonus = Number(values.membershipBonusCredits || 0);
            if (!Number.isFinite(bonus) || bonus < 0) {
                message.error("赠送积分不能为负数");
                return;
            }
            amountMicrocredits = Math.round(bonus * MICRO_CREDITS_PER_CREDIT);
            if (!Number.isSafeInteger(amountMicrocredits) || amountMicrocredits < 0) {
                message.error("赠送积分超出可安全处理的范围");
                return;
            }
        } else {
            const amount = Number(values.amount);
            amountMicrocredits = Math.round(amount * MICRO_CREDITS_PER_CREDIT);
            if (!Number.isFinite(amount) || amount <= 0 || !Number.isSafeInteger(amountMicrocredits) || amountMicrocredits <= 0) {
                message.error("积分面额超出可安全处理的范围");
                return;
            }
            allowedCapability = values.allowedCapability || "";
        }

        const totalMicrocredits = amountMicrocredits * count;
        if (amountMicrocredits > 0 && !Number.isSafeInteger(totalMicrocredits)) {
            message.error("批次总积分超出可安全处理的范围");
            return;
        }

        setPendingCreate({
            kind,
            amountMicrocredits,
            storageBytes,
            storageDurationDays,
            membershipGroup,
            membershipGroupName: membershipGroup ? groupNameByCode.get(membershipGroup) || membershipGroup : undefined,
            membershipDays,
            count,
            totalMicrocredits,
            note: values.note?.trim() || undefined,
            onePerUser: Boolean(values.onePerUser),
            allowedCapability,
            expiresAt,
        });
    };

    const createBatch = async () => {
        if (!pendingCreate || createInFlightRef.current) return;
        createInFlightRef.current = true;
        setCreating(true);
        try {
            const result = await createAdminRedeemBatch({
                kind: pendingCreate.kind,
                amountMicrocredits: pendingCreate.amountMicrocredits,
                storageBytes: pendingCreate.storageBytes,
                storageDurationDays: pendingCreate.storageDurationDays,
                membershipGroup: pendingCreate.membershipGroup,
                membershipDays: pendingCreate.membershipDays,
                count: pendingCreate.count,
                note: pendingCreate.note,
                onePerUser: pendingCreate.onePerUser,
                allowedCapability: pendingCreate.allowedCapability,
                expiresAt: pendingCreate.expiresAt,
            });
            setPendingCreate(null);
            form.resetFields();
            onCreateOpenChange(false);
            setGeneratedCodes(result.codes);
            setGeneratedBatchId(result.batch.id);
            setPage(1);
            await reload(1, pageSize);
            message.success(`已生成 ${result.codes.length} 个${redeemKindLabel(pendingCreate.kind)}兑换码`);
        } catch (error) {
            const detail = error instanceof Error ? error.message : "生成兑换码失败";
            if (isMutationResultUncertain(error)) {
                setPendingCreate(null);
                form.resetFields();
                onCreateOpenChange(false);
                onCreateBlockedChange(true);
                setPage(1);
                setKeyword("");
                setValidity("all");
                const refreshed = await reload(1, pageSize, { keyword: "", validity: "all" });
                setUncertainCreateNotice(`上一次生成请求的结果暂时无法确认：${detail}。${refreshed ? "已切换到未筛选的完整列表，请核对最新批次。" : "完整列表刷新失败，请在网络恢复后再次刷新。"} 核对完成前，生成入口已暂停。`);
                message.warning({ content: "生成结果待核对，系统没有自动重试。请检查完整批次列表后再继续。", duration: 7 });
            } else {
                setPendingCreate(null);
                message.error(detail);
            }
        } finally {
            createInFlightRef.current = false;
            setCreating(false);
        }
    };

    const disableBatch = async (batch: RedeemBatch) => {
        if (batchMutationsRef.current.has(batch.id)) return;
        batchMutationsRef.current.add(batch.id);
        setDisablingBatchIds((current) => new Set(current).add(batch.id));
        try {
            const result = await disableAdminRedeemBatch(batch.id);
            message.success(`已禁用 ${result.disabledCount} 个兑换码`);
        } catch (error) {
            const detail = error instanceof Error ? error.message : "禁用批次失败";
            if (isMutationResultUncertain(error)) message.warning({ content: `禁用结果暂时无法确认：${detail}。已刷新批次状态，请核对后再操作。`, duration: 6 });
            else message.error(detail);
        } finally {
            batchMutationsRef.current.delete(batch.id);
            setDisablingBatchIds((current) => {
                const next = new Set(current);
                next.delete(batch.id);
                return next;
            });
            await reload(page, pageSize);
        }
    };

    const columns: ColumnsType<RedeemBatch> = [
        { title: "创建时间", dataIndex: "createdAt", width: 120, render: (value: string) => <AdminRecordTime value={value} /> },
        {
            title: "批次",
            width: 230,
            render: (_, batch) => (
                <AdminRecordCell
                    primary={
                        <div className="flex flex-wrap items-center gap-1.5">
                            {renderRedeemKindBadge(batch.kind)}
                            <button type="button" className="admin-table-primary-link" onClick={() => setSelectedBatch(batch)}>
                                {batch.note || "未备注批次"}
                            </button>
                            {normalizeRedeemKind(batch.kind) === "credits" && batch.allowedCapability ? <AdminStatusBadge label={redeemCapabilityLabel(batch.allowedCapability)} tone={batch.allowedCapability === "image" ? "warning" : "info"} /> : null}
                            {batch.onePerUser ? <AdminStatusBadge label="限兑 1 次" tone="info" /> : null}
                        </div>
                    }
                    secondary={batch.id}
                />
            ),
        },
        {
            title: "单码权益",
            key: "reward",
            width: 170,
            render: (_, batch) => <span className="font-medium tabular-nums">{formatRedeemRewardSummary(batch, groupNameByCode)}</span>,
        },
        { title: "总数", dataIndex: "count", width: 72, align: "right", render: (value) => <span className="tabular-nums">{value}</span> },
        { title: "状态分布", width: 280, align: "center", render: (_, batch) => <BatchStatusDistribution batch={batch} /> },
        { title: "过期时间", dataIndex: "expiresAt", width: 125, render: (value?: string) => (value ? <AdminRecordTime value={value} /> : <AdminFieldTag>永久有效</AdminFieldTag>) },
        {
            title: "操作",
            width: 220,
            align: "center",
            render: (_, batch) => (
                <div className="flex justify-center">
                    <AdminRowActions
                        primary={{ label: "查看明细", icon: <Eye className="size-3.5" />, onClick: () => setSelectedBatch(batch) }}
                        actions={[
                            {
                                key: "disable",
                                label: "禁用批次",
                                icon: <Ban className="size-3.5" />,
                                danger: true,
                                disabled: (batch.availableCount ?? 0) <= 0 || disablingBatchIds.has(batch.id),
                                confirm: {
                                    title: "禁用该批次的可用兑换码？",
                                    description: `${batch.note || `批次 ${batch.id.slice(0, 8)}`}：${formatBatchDisableImpact(batch, groupNameByCode)}；已核销和已过期记录不变，操作不可撤销。`,
                                    okText: "确认禁用",
                                },
                                onClick: () => disableBatch(batch),
                            },
                        ]}
                    />
                </div>
            ),
        },
    ];
    const hasFilters = Boolean(keyword.trim() || validity !== "all");
    const purchaseUrlDirty = purchaseUrlDraft.trim() !== (appearanceSetting?.redeemPurchaseUrl || "").trim();

    return (
        <div className="admin-redemption-codes flex min-h-0 flex-1 flex-col gap-3">
            {/* 联动小铺发卡支付开关 + 店铺链接快捷设置条 */}
            <section className="flex flex-wrap items-center gap-3 rounded-xl border border-[var(--admin-card-border)] bg-[var(--admin-layer-1)] px-4 py-3" aria-label="内置发卡购买链接配置">
                <div className="flex items-center gap-2 text-xs font-medium text-[var(--admin-text-primary)] shrink-0">
                    <Link2 className="size-4 text-sky-400" aria-hidden="true" />
                    <span>联动小铺店铺链接</span>
                </div>
                <Input
                    className="min-w-[240px] flex-1"
                    value={purchaseUrlDraft}
                    maxLength={500}
                    allowClear
                    placeholder="填写外部发卡店铺网址，例如：https://wzyp.cn/shop/9FSLSKTX"
                    onChange={(event) => setPurchaseUrlDraft(event.target.value)}
                    onPressEnter={() => void savePurchaseUrl()}
                />
                <div className="flex flex-wrap items-center gap-2 shrink-0">
                    <Button type="primary" loading={savingPurchaseUrl} disabled={!purchaseUrlDirty} onClick={() => void savePurchaseUrl()}>
                        保存链接
                    </Button>
                    {purchaseUrlDraft.trim() ? (
                        <Button icon={<ExternalLink className="size-3.5" />} href={purchaseUrlDraft.trim()} target="_blank" rel="noopener noreferrer">
                            打开预览
                        </Button>
                    ) : null}
                    <div className="flex items-center gap-2 rounded-lg border border-[var(--admin-card-border)] bg-[var(--admin-layer-2)] px-2.5 py-1.5">
                        <span className="text-xs text-[var(--admin-text-secondary)]">兑换页下方「发卡购买」</span>
                        <Switch size="sm" checked={Boolean(featureSetting?.redeemShopEnabled)} loading={togglingRedeemShop || featureSetting === null} onChange={(checked) => void toggleRedeemShopVisible(checked)} />
                    </div>
                </div>
            </section>

            {uncertainCreateNotice ? (
                <div className="admin-redemption-uncertain-notice" role="alert">
                    <div>
                        <strong>生成结果待核对</strong>
                        <p>{uncertainCreateNotice}</p>
                    </div>
                    <Button
                        loading={loading}
                        onClick={() => {
                            void (async () => {
                                setKeyword("");
                                setValidity("all");
                                setPage(1);
                                const refreshed = await reload(1, pageSize, { keyword: "", validity: "all" });
                                if (!refreshed) return;
                                setUncertainCreateNotice("");
                                onCreateBlockedChange(false);
                                message.success("完整批次列表已刷新，请确认没有重复批次后再生成");
                            })();
                        }}
                    >
                        刷新完整列表
                    </Button>
                </div>
            ) : null}
            <section className="flex min-h-0 flex-1" aria-label="兑换码批次列表">
                <AdminDataTable
                    toolbar={
                        <Input
                            allowClear
                            aria-label="搜索兑换码批次"
                            className="app-list-search"
                            prefix={<Search className="size-4 text-foreground/40" />}
                            value={keyword}
                            placeholder="搜索批次备注、积分或数量"
                            onChange={(event) => {
                                setKeyword(event.target.value);
                                setPage(1);
                            }}
                        />
                    }
                    toolbarActive={hasFilters}
                    toolbarFilters={
                        <Select<BatchValidity>
                            aria-label="按批次到期状态筛选"
                            className="w-44"
                            value={validity}
                            onChange={(value) => {
                                setValidity(value);
                                setPage(1);
                            }}
                            options={[
                                { label: "全部到期状态", value: "all" },
                                { label: "批次未到期", value: "active" },
                                { label: "批次已到期", value: "expired" },
                            ]}
                        />
                    }
                    onReset={() => {
                        setKeyword("");
                        setValidity("all");
                        setPage(1);
                    }}
                    trailing={
                        <Button
                            type="text"
                            size="small"
                            icon={<RefreshCw className="size-3.5" />}
                            loading={loading}
                            onClick={() => {
                                void reload();
                            }}
                        >
                            刷新
                        </Button>
                    }
                    table={{ className: "app-data-table", rowKey: "id", size: "small", loading, pagination: false, columns, dataSource: batches, tableLayout: "fixed", scroll: { x: 1200 } }}
                    empty={
                        <AdminTableEmpty
                            filtered={hasFilters}
                            title={listError ? "批次读取失败" : !hasFilters ? "暂无兑换码批次" : undefined}
                            description={listError || (!hasFilters ? "支持生成积分卡、云端容量卡和会员卡，生成后的批次会集中展示和追踪。" : undefined)}
                            action={
                                !listError && !hasFilters && !uncertainCreateNotice ? (
                                    <Button type="primary" icon={<TicketCheck className="size-4" />} onClick={() => onCreateOpenChange(true)}>
                                        生成首个批次
                                    </Button>
                                ) : undefined
                            }
                        />
                    }
                    footer={
                        <PaginationBar
                            alwaysShow
                            current={page}
                            pageSize={pageSize}
                            total={total}
                            onChange={(nextPage, nextPageSize) => {
                                setPage(nextPageSize !== pageSize ? 1 : nextPage);
                                setPageSize(nextPageSize);
                            }}
                        />
                    }
                />
            </section>

            <CreateRedeemBatchDrawer
                open={createOpen}
                creating={creating}
                pending={pendingCreate}
                form={form}
                userGroups={userGroups}
                topupProducts={topupProducts}
                watchedAmount={watchedAmount}
                watchedCount={watchedCount}
                draftTotal={draftTotal}
                onClose={closeCreateDrawer}
                onPreview={previewCreate}
                onPendingChange={setPendingCreate}
                onConfirm={() => void createBatch()}
            />

            <GeneratedCodesModal
                codes={generatedCodes}
                batchId={generatedBatchId}
                onClose={() => {
                    setGeneratedCodes([]);
                    setGeneratedBatchId("");
                }}
            />
            <RedeemBatchCodesDrawer key={selectedBatch?.id || "closed"} batch={selectedBatch} groupNameByCode={groupNameByCode} onClose={() => setSelectedBatch(null)} onBatchChanged={() => reload(page, pageSize)} />
        </div>
    );
}

export function renderCodeStatus(status: AdminRedeemCode["status"]) {
    const config: Record<AdminRedeemCode["status"], { label: string; tone: AdminStatusTone }> = {
        unused: { label: "可用", tone: "success" },
        redeemed: { label: "已核销", tone: "info" },
        disabled: { label: "已禁用", tone: "neutral" },
        expired: { label: "已过期", tone: "warning" },
    };
    const configForStatus = config[status] || { label: "未知状态", tone: "neutral" as const };
    return <AdminStatusBadge label={configForStatus.label} tone={configForStatus.tone} />;
}

export function isMutationResultUncertain(error: unknown) {
    if (!(error instanceof ApiError)) return true;
    return error.status === undefined || error.retryable || error.status >= 500;
}

function formatBatchDisableImpact(batch: RedeemBatch, groupNameByCode: Map<string, string>) {
    const availableCount = batch.availableCount ?? 0;
    const summary = formatRedeemRewardSummary(batch, groupNameByCode);
    return `将禁用当前 ${availableCount} 个可用${redeemKindLabel(batch.kind)}兑换码（单码 ${summary}）`;
}

export function formatTime(value?: string | null) {
    return value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "--";
}
