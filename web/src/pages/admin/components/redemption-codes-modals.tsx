// 兑换码批次的创建抽屉、生成结果与批次明细弹窗（支持积分卡、云端容量卡、会员卡）。

import { App, Button, Form, Input, InputNumber, Popconfirm, Segmented, Space, Switch } from "antd";
import { AdminDrawer, AdminModal } from "@/pages/admin/ui/overlays";
import { AdminFieldTag, AdminRecordCell, AdminRecordFacts, AdminRecordTime } from "../ui/record";
import { Ban, Copy, KeyRound, TicketCheck } from "lucide-react";
import { formatCredits } from "@/constant/credits";
import { formatStorageCapacity, formatStorageDuration } from "@/lib/account-storage-usage";
import type { TopupProduct } from "@/services/api/payments";
import type { UserGroup } from "@/services/api/user-groups";
import { disableAdminRedeemCode, listAdminRedeemBatchCodes, normalizeRedeemKind, redeemCapabilityLabel, redeemKindLabel, type AdminRedeemCode, type RedeemAllowedCapability, type RedeemBatch, type RedeemKind } from "@/services/api/wallet";
import { AdminDataTable, AdminExportButton, AdminStatusBadge, AdminTableEmpty } from "./admin-ui";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { type ColumnsType } from "antd/es/table";
import { Select } from "@/components/ui/base/select";
import { PaginationBar } from "@/pages/admin/components/admin-ui";
import {
    BYTES_PER_GB,
    BYTES_PER_TB,
    DEFAULT_CREATE_VALUES,
    DETAIL_STATUS_LABELS,
    type DetailStatus,
    GENERATED_PREVIEW_LIMIT,
    MICRO_CREDITS_PER_CREDIT,
    type PendingRedeemBatch,
    type RedeemFormValues,
    formatRedeemRewardSummary,
    formatTime,
    isMutationResultUncertain,
    renderCodeStatus,
    renderRedeemKindBadge,
} from "./redemption-codes-panel";

export function CreateRedeemBatchDrawer({
    open,
    creating,
    pending,
    form,
    userGroups,
    topupProducts,
    watchedAmount,
    watchedCount,
    draftTotal,
    onClose,
    onPreview,
    onPendingChange,
    onConfirm,
}: {
    open: boolean;
    creating: boolean;
    pending: PendingRedeemBatch | null;
    form: ReturnType<typeof Form.useForm<RedeemFormValues>>[0];
    userGroups: UserGroup[];
    topupProducts: TopupProduct[];
    watchedAmount?: number | null;
    watchedCount?: number | null;
    draftTotal: number | null;
    onClose: () => void;
    onPreview: (values: RedeemFormValues) => void;
    onPendingChange: (values: PendingRedeemBatch | null) => void;
    onConfirm: () => void;
}) {
    const watchedKind = normalizeRedeemKind(Form.useWatch("kind", form));
    const watchedStorageValue = Form.useWatch("storageValue", form);
    const watchedStorageUnit = (Form.useWatch("storageUnit", form) as "GB" | "TB" | undefined) || "GB";
    const watchedStorageDurationMode = (Form.useWatch("storageDurationMode", form) as "permanent" | "days" | undefined) || "days";
    const watchedStorageDurationDays = Form.useWatch("storageDurationDays", form);
    const watchedMembershipGroup = Form.useWatch("membershipGroup", form) as string | undefined;
    const watchedMembershipDays = Form.useWatch("membershipDays", form);
    const watchedMembershipBonusCredits = Form.useWatch("membershipBonusCredits", form);
    const watchedOnePerUser = Form.useWatch("onePerUser", form);
    const watchedAllowedCapability = Form.useWatch("allowedCapability", form) as RedeemAllowedCapability | undefined;
    const watchedExpiresAt = Form.useWatch("expiresAt", form) as string | undefined;

    const applyTemplateProduct = (productId: string) => {
        const product = topupProducts.find((item) => item.id === productId);
        if (!product) return;
        if (product.kind === "storage") {
            const isTB = product.storageBytes >= BYTES_PER_TB && product.storageBytes % BYTES_PER_TB === 0;
            const value = isTB ? product.storageBytes / BYTES_PER_TB : Number((product.storageBytes / BYTES_PER_GB).toFixed(2));
            form.setFieldsValue({
                kind: "storage",
                storageValue: value,
                storageUnit: isTB ? "TB" : "GB",
                storageDurationMode: product.storageDurationDays > 0 ? "days" : "permanent",
                storageDurationDays: product.storageDurationDays > 0 ? product.storageDurationDays : 30,
                note: product.name,
            });
            return;
        }
        if (product.kind === "membership") {
            form.setFieldsValue({
                kind: "membership",
                membershipGroup: product.membershipGroup || userGroups[0]?.code,
                membershipDays: product.membershipDays || 30,
                membershipBonusCredits: product.creditsMicrocredits ? Number((product.creditsMicrocredits / MICRO_CREDITS_PER_CREDIT).toFixed(6)) : 0,
                note: product.name,
            });
            return;
        }
        form.setFieldsValue({
            kind: "credits",
            amount: Number((product.creditsMicrocredits / MICRO_CREDITS_PER_CREDIT).toFixed(6)),
            note: product.name,
        });
    };

    const singleRewardPreview = (() => {
        if (watchedKind === "storage") {
            const val = Number(watchedStorageValue);
            if (!Number.isFinite(val) || val <= 0) return "--";
            const bytes = Math.round(val * (watchedStorageUnit === "TB" ? BYTES_PER_TB : BYTES_PER_GB));
            const duration = watchedStorageDurationMode === "permanent" ? "永久有效" : Number(watchedStorageDurationDays) > 0 ? formatStorageDuration(Number(watchedStorageDurationDays)) : "--";
            return `+${formatStorageCapacity(bytes)} · ${duration}`;
        }
        if (watchedKind === "membership") {
            const groupLabel = userGroups.find((group) => group.code === watchedMembershipGroup)?.name || watchedMembershipGroup || "未选用户组";
            const days = Number(watchedMembershipDays);
            const bonus = Number(watchedMembershipBonusCredits || 0);
            const bonusText = bonus > 0 ? `（赠 ${formatCredits(Math.round(bonus * MICRO_CREDITS_PER_CREDIT))} 积分）` : "";
            return days > 0 ? `${groupLabel} · ${days} 天${bonusText}` : "--";
        }
        return Number(watchedAmount) > 0 ? `${formatCredits(Math.round(Number(watchedAmount) * MICRO_CREDITS_PER_CREDIT))} 积分` : "--";
    })();

    const batchTotalPreview = (() => {
        const count = Number(watchedCount);
        if (!Number.isInteger(count) || count <= 0) return "--";
        if (watchedKind === "storage") {
            const val = Number(watchedStorageValue);
            if (!Number.isFinite(val) || val <= 0) return "--";
            const totalBytes = Math.round(val * (watchedStorageUnit === "TB" ? BYTES_PER_TB : BYTES_PER_GB)) * count;
            return Number.isSafeInteger(totalBytes) ? `共 +${formatStorageCapacity(totalBytes)}` : "--";
        }
        if (watchedKind === "membership") {
            const days = Number(watchedMembershipDays);
            const bonus = Number(watchedMembershipBonusCredits || 0);
            const bonusTotal = bonus > 0 ? ` · 赠 ${formatCredits(Math.round(bonus * MICRO_CREDITS_PER_CREDIT) * count)} 积分` : "";
            return days > 0 ? `${count} 张 × ${days} 天${bonusTotal}` : "--";
        }
        return draftTotal !== null ? `${formatCredits(draftTotal)} 积分` : "--";
    })();

    return (
        <>
            <AdminDrawer
                title="生成兑换码批次"
                open={open && !pending}
                size="min(620px, 100vw)"
                onClose={onClose}
                rootClassName="admin-redemption-drawer"
                destroyOnHidden
                mask={{ closable: !creating && !pending }}
                keyboard={!creating && !pending}
                closable={!creating && !pending}
                footer={
                    <div className="flex justify-end gap-2">
                        <Button disabled={creating || Boolean(pending)} onClick={onClose}>
                            取消
                        </Button>
                        <Button type="primary" loading={creating} disabled={Boolean(pending)} icon={<TicketCheck className="size-4" />} onClick={() => form.submit()}>
                            核对并继续
                        </Button>
                    </div>
                }
            >
                <div className="admin-redemption-drawer-intro">
                    <span className="admin-redemption-drawer-intro-icon" aria-hidden="true">
                        <KeyRound className="size-4" />
                    </span>
                    <div>
                        <strong>批量生成多类型兑换码（积分 / 云端容量 / 会员卡）</strong>
                        <p>确认后会一次性写入完整批次，可直接导出 TXT 上架到发卡平台。接口没有自动重试，遇到网络异常请先回列表核对。</p>
                    </div>
                </div>
                <Form form={form} layout="vertical" requiredMark={false} initialValues={DEFAULT_CREATE_VALUES} onFinish={onPreview}>
                    <section className="admin-redemption-drawer-section">
                        <div className="admin-redemption-drawer-section-heading">
                            <h3>兑换权益与批次参数</h3>
                            <p>支持直接生成积分、存储扩容和会员卡；也可从已有充值商品一键套用参数。</p>
                        </div>

                        {topupProducts.length > 0 ? (
                            <Form.Item label="从已有在线商品一键套用（可选）" extra="选择后会自动填好类型、面额/容量/会员参数和备注，您也可以继续手动微调。">
                                <Select<string>
                                    allowClear
                                    placeholder="选择已有商品快速填参…"
                                    onChange={(value) => {
                                        if (value) applyTemplateProduct(value);
                                    }}
                                    options={topupProducts.map((product) => ({
                                        value: product.id,
                                        label: `[${redeemKindLabel(product.kind)}] ${product.name}`,
                                    }))}
                                />
                            </Form.Item>
                        ) : null}

                        <Form.Item name="kind" label="兑换码类型">
                            <Segmented<RedeemKind>
                                block
                                options={[
                                    { label: "积分卡", value: "credits" },
                                    { label: "云端容量卡", value: "storage" },
                                    { label: "会员卡", value: "membership" },
                                ]}
                            />
                        </Form.Item>

                        {watchedKind === "credits" ? (
                            <div className="admin-redemption-form-grid">
                                <Form.Item
                                    name="amount"
                                    label="每个兑换码的积分"
                                    rules={[
                                        { required: true, message: "请填写积分面额" },
                                        {
                                            validator: (_, value) => {
                                                const numberValue = Number(value);
                                                const microcredits = Math.round(numberValue * MICRO_CREDITS_PER_CREDIT);
                                                return Number.isFinite(numberValue) && numberValue > 0 && Number.isSafeInteger(microcredits) && microcredits > 0 ? Promise.resolve() : Promise.reject(new Error("请输入大于 0 的积分"));
                                            },
                                        },
                                    ]}
                                >
                                    <InputNumber className="w-full" min={0.000001} precision={6} placeholder="例如 100" />
                                </Form.Item>
                                <Form.Item
                                    name="count"
                                    label="生成数量"
                                    rules={[
                                        { required: true, message: "请填写生成数量" },
                                        { validator: (_, value) => (Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 5000 ? Promise.resolve() : Promise.reject(new Error("请输入 1–5000 的整数"))) },
                                    ]}
                                >
                                    <InputNumber className="w-full" min={1} max={5000} precision={0} placeholder="例如 100" />
                                </Form.Item>
                            </div>
                        ) : null}

                        {watchedKind === "storage" ? (
                            <>
                                <div className="admin-redemption-form-grid">
                                    <Form.Item
                                        name="storageValue"
                                        label="单码扩容大小"
                                        rules={[{ required: true, message: "请填写扩容大小" }, { validator: (_, value) => (Number(value) > 0 ? Promise.resolve() : Promise.reject(new Error("容量必须大于 0"))) }]}
                                    >
                                        <InputNumber className="w-full" min={1} max={102400} precision={2} placeholder="例如 100" />
                                    </Form.Item>
                                    <Form.Item name="storageUnit" label="容量单位">
                                        <Segmented
                                            block
                                            options={[
                                                { label: "GB", value: "GB" },
                                                { label: "TB", value: "TB" },
                                            ]}
                                        />
                                    </Form.Item>
                                </div>
                                <div className="admin-redemption-form-grid">
                                    <Form.Item name="storageDurationMode" label="扩容有效期方式">
                                        <Segmented
                                            block
                                            options={[
                                                { label: "指定天数", value: "days" },
                                                { label: "永久有效", value: "permanent" },
                                            ]}
                                        />
                                    </Form.Item>
                                    <Form.Item
                                        name="count"
                                        label="生成数量"
                                        rules={[
                                            { required: true, message: "请填写生成数量" },
                                            { validator: (_, value) => (Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 5000 ? Promise.resolve() : Promise.reject(new Error("请输入 1–5000 的整数"))) },
                                        ]}
                                    >
                                        <InputNumber className="w-full" min={1} max={5000} precision={0} placeholder="例如 50" />
                                    </Form.Item>
                                </div>
                                {watchedStorageDurationMode === "days" ? (
                                    <Form.Item
                                        name="storageDurationDays"
                                        label="扩容有效天数"
                                        extra={
                                            <Space size={6} className="mt-1">
                                                {[
                                                    { label: "月卡 30 天", days: 30 },
                                                    { label: "季卡 90 天", days: 90 },
                                                    { label: "半年 180 天", days: 180 },
                                                    { label: "年卡 365 天", days: 365 },
                                                ].map((preset) => (
                                                    <Button key={preset.days} size="small" onClick={() => form.setFieldValue("storageDurationDays", preset.days)}>
                                                        {preset.label}
                                                    </Button>
                                                ))}
                                            </Space>
                                        }
                                        rules={[
                                            { required: true, message: "请填写有效天数" },
                                            { validator: (_, value) => (Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 3650 ? Promise.resolve() : Promise.reject(new Error("请输入 1–3650 的整数"))) },
                                        ]}
                                    >
                                        <InputNumber className="w-full" min={1} max={3650} precision={0} suffix="天" />
                                    </Form.Item>
                                ) : null}
                            </>
                        ) : null}

                        {watchedKind === "membership" ? (
                            <>
                                <div className="admin-redemption-form-grid">
                                    <Form.Item name="membershipGroup" label="开通用户组（会员等级）" rules={[{ required: true, message: "请选择绑定的用户组" }]}>
                                        <Select<string> placeholder="选择会员对应的用户组" options={userGroups.map((group) => ({ value: group.code, label: `${group.name} (${group.code})` }))} />
                                    </Form.Item>
                                    <Form.Item
                                        name="count"
                                        label="生成数量"
                                        rules={[
                                            { required: true, message: "请填写生成数量" },
                                            { validator: (_, value) => (Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 5000 ? Promise.resolve() : Promise.reject(new Error("请输入 1–5000 的整数"))) },
                                        ]}
                                    >
                                        <InputNumber className="w-full" min={1} max={5000} precision={0} placeholder="例如 50" />
                                    </Form.Item>
                                </div>
                                <div className="admin-redemption-form-grid">
                                    <Form.Item
                                        name="membershipDays"
                                        label="会员有效天数"
                                        extra={
                                            <Space size={4} wrap className="mt-1">
                                                {[
                                                    { label: "周卡 7天", days: 7 },
                                                    { label: "月卡 30天", days: 30 },
                                                    { label: "季卡 90天", days: 90 },
                                                    { label: "年卡 365天", days: 365 },
                                                ].map((preset) => (
                                                    <Button key={preset.days} size="small" onClick={() => form.setFieldValue("membershipDays", preset.days)}>
                                                        {preset.label}
                                                    </Button>
                                                ))}
                                            </Space>
                                        }
                                        rules={[
                                            { required: true, message: "请填写会员有效天数" },
                                            { validator: (_, value) => (Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 3650 ? Promise.resolve() : Promise.reject(new Error("请输入 1–3650 的整数"))) },
                                        ]}
                                    >
                                        <InputNumber className="w-full" min={1} max={3650} precision={0} suffix="天" />
                                    </Form.Item>
                                    <Form.Item name="membershipBonusCredits" label="额外赠送积分（可选）" extra="填 0 表示只开会员不赠积分；多张会员卡兑换自动按时间顺延叠加。">
                                        <InputNumber className="w-full" min={0} precision={6} placeholder="例如 100（可为 0）" />
                                    </Form.Item>
                                </div>
                            </>
                        ) : null}

                        <Form.Item
                            name="expiresAt"
                            label="卡密兑换截止时间"
                            extra="留空表示卡密永不过期；用户在此时间前完成核销即可。"
                            rules={[
                                {
                                    validator: (_, value) => {
                                        if (!value) return Promise.resolve();
                                        const timestamp = new Date(value).getTime();
                                        return Number.isFinite(timestamp) && timestamp > Date.now() ? Promise.resolve() : Promise.reject(new Error("过期时间必须晚于当前时间"));
                                    },
                                },
                            ]}
                        >
                            <Input type="datetime-local" aria-label="批次过期时间" />
                        </Form.Item>

                        {watchedKind === "credits" ? (
                            <Form.Item name="allowedCapability" label="可用能力范围" extra="可选。限制本次卡密积分仅能用于图片或视频（通用积分无限制）。">
                                <Segmented
                                    block
                                    options={[
                                        { label: "无限制", value: "" },
                                        { label: "仅限图片", value: "image" },
                                        { label: "仅限视频", value: "video" },
                                    ]}
                                />
                            </Form.Item>
                        ) : null}

                        <div className="mb-5 flex items-center justify-between gap-4 rounded-lg border border-[var(--admin-card-border)] px-3.5 py-2.5">
                            <div className="min-w-0">
                                <div className="text-[13px] font-medium text-[var(--admin-text-primary)]">限制单账号兑换次数</div>
                                <div className="mt-0.5 text-xs text-[var(--admin-text-muted)]">{watchedOnePerUser ? "已开启：同一账号在本批次内最多兑换 1 次" : "未限制：同一账号可兑换本批次多个兑换码"}</div>
                            </div>
                            <Form.Item name="onePerUser" valuePropName="checked" noStyle>
                                <Switch aria-label="限制单账号兑换次数" />
                            </Form.Item>
                        </div>

                        <Form.Item name="note" label="批次备注" extra="用于后台列表区分和发卡商品名称显示（容量卡/会员卡兑换后会作为权益名称展示）。">
                            <Input.TextArea rows={2} maxLength={500} showCount placeholder="例如：月卡-SVIP 100GB 云端存储 / VIP 月卡（赠 100 积分）" />
                        </Form.Item>

                        <dl className="admin-redemption-live-summary" aria-label="待生成批次摘要">
                            <div>
                                <dt>兑换类型</dt>
                                <dd>{redeemKindLabel(watchedKind)}</dd>
                            </div>
                            <div>
                                <dt>单码权益</dt>
                                <dd>{singleRewardPreview}</dd>
                            </div>
                            <div className="is-emphasis">
                                <dt>批次总量</dt>
                                <dd>{batchTotalPreview}</dd>
                            </div>
                            <div>
                                <dt>生成数量</dt>
                                <dd>{Number.isInteger(Number(watchedCount)) && Number(watchedCount) > 0 ? `${Number(watchedCount)} 个` : "--"}</dd>
                            </div>
                            <div>
                                <dt>账号限兑</dt>
                                <dd>{watchedOnePerUser ? "单账号限兑 1 次" : "不限次数"}</dd>
                            </div>
                            <div>
                                <dt>卡密有效期</dt>
                                <dd>{watchedExpiresAt ? watchedExpiresAt.replace("T", " ") : "永久有效"}</dd>
                            </div>
                        </dl>
                    </section>
                </Form>
            </AdminDrawer>

            <AdminModal
                title="确认生成兑换码批次"
                open={Boolean(pending)}
                okText="确认生成"
                cancelText="返回修改"
                onCancel={() => {
                    if (!creating) onPendingChange(null);
                }}
                onOk={onConfirm}
                confirmLoading={creating}
                mask={{ closable: !creating }}
                closable={!creating}
                keyboard={!creating}
                destroyOnHidden
            >
                {pending ? (
                    <div className="admin-operation-confirmation">
                        <p className="admin-operation-confirmation-copy">请核对本批次的兑换类型、单码权益和数量。确认后会立即生成，不能撤销整批记录。</p>
                        <dl className="admin-operation-confirmation-grid">
                            <div>
                                <dt>兑换类型</dt>
                                <dd>{redeemKindLabel(pending.kind)}</dd>
                            </div>
                            <div>
                                <dt>单码权益</dt>
                                <dd className="is-positive">{formatRedeemRewardSummary(pending, pending.membershipGroupName ? new Map([[pending.membershipGroup, pending.membershipGroupName]]) : undefined)}</dd>
                            </div>
                            <div>
                                <dt>生成数量</dt>
                                <dd>{pending.count} 个</dd>
                            </div>
                            <div>
                                <dt>卡密截止时间</dt>
                                <dd>{pending.expiresAt ? formatTime(pending.expiresAt) : "永久有效"}</dd>
                            </div>
                            {pending.kind === "credits" ? (
                                <div>
                                    <dt>可用范围</dt>
                                    <dd>{redeemCapabilityLabel(pending.allowedCapability)}</dd>
                                </div>
                            ) : null}
                            <div>
                                <dt>账号限兑</dt>
                                <dd>{pending.onePerUser ? "单账号限兑 1 次" : "不限次数"}</dd>
                            </div>
                            <div className="is-wide">
                                <dt>批次备注</dt>
                                <dd>{pending.note || "未填写"}</dd>
                            </div>
                        </dl>
                    </div>
                ) : null}
            </AdminModal>
        </>
    );
}

export function BatchStatusDistribution({ batch }: { batch: RedeemBatch }) {
    return (
        <div className="admin-redemption-status-distribution" aria-label={`可用 ${batch.availableCount ?? 0}，已核销 ${batch.redeemedCount ?? 0}，已过期 ${batch.expiredCount ?? 0}，已禁用 ${batch.disabledCount ?? 0}`}>
            <AdminStatusBadge label={`可用 ${batch.availableCount ?? 0}`} tone="success" />
            <AdminStatusBadge label={`核销 ${batch.redeemedCount ?? 0}`} tone="info" />
            <AdminStatusBadge label={`过期 ${batch.expiredCount ?? 0}`} tone="warning" />
            <AdminStatusBadge label={`禁用 ${batch.disabledCount ?? 0}`} tone="neutral" />
        </div>
    );
}

export function GeneratedCodesModal({ codes, batchId, onClose }: { codes: string[]; batchId: string; onClose: () => void }) {
    const { message } = App.useApp();
    const content = codes.join("\n");
    const previewContent = codes.slice(0, GENERATED_PREVIEW_LIMIT).join("\n");
    const copy = async () => {
        try {
            await navigator.clipboard.writeText(content);
            message.success("全部兑换码已复制");
        } catch {
            message.error("复制失败，请使用下载 TXT 保存兑换码");
        }
    };
    return (
        <AdminModal
            title={`已生成 ${codes.length} 个兑换码`}
            open={codes.length > 0}
            onCancel={onClose}
            destroyOnHidden
            footer={
                <Space>
                    <Button onClick={onClose}>完成</Button>
                    <Button icon={<Copy className="size-4" />} onClick={() => void copy()}>
                        复制全部
                    </Button>
                    <AdminExportButton
                        type="primary"
                        exportFile={() => new Blob([content + "\n"], { type: "text/plain;charset=utf-8" })}
                        fileName={() => `兑换码-${batchId.slice(0, 8) || "新批次"}-${new Date().toISOString().slice(0, 10)}.txt`}
                        label="下载 TXT"
                    />
                </Space>
            }
            width={760}
        >
            <div className="admin-redemption-sensitive-notice" role="status">
                兑换码已加密保存，可在批次明细中再次查看；它们仍属于敏感信息，不会写入浏览器存储，建议立即下载一份用于上架发卡平台。
            </div>
            {codes.length > GENERATED_PREVIEW_LIMIT ? (
                <p className="admin-generated-codes-preview-note">
                    为保持页面流畅，这里仅预览前 {GENERATED_PREVIEW_LIMIT} 个；复制和下载仍包含全部 {codes.length} 个兑换码。
                </p>
            ) : null}
            <Input.TextArea aria-label="新生成的兑换码预览" value={previewContent} readOnly autoSize={{ minRows: 10, maxRows: 18 }} className="font-mono text-xs" />
        </AdminModal>
    );
}

export function RedeemBatchCodesDrawer({ batch, groupNameByCode, onClose, onBatchChanged }: { batch: RedeemBatch | null; groupNameByCode?: Map<string, string>; onClose: () => void; onBatchChanged: () => void | Promise<unknown> }) {
    const { message } = App.useApp();
    const [batchSummary, setBatchSummary] = useState<RedeemBatch | null>(batch);
    const [codes, setCodes] = useState<AdminRedeemCode[]>([]);
    const [loading, setLoading] = useState(false);
    const [detailError, setDetailError] = useState("");
    const [plaintextAvailable, setPlaintextAvailable] = useState(true);
    const [status, setStatus] = useState<DetailStatus>("all");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(50);
    const [total, setTotal] = useState(0);
    const [disablingCodeIds, setDisablingCodeIds] = useState<Set<string>>(() => new Set());
    const requestRef = useRef(0);
    const codeMutationsRef = useRef(new Set<string>());

    const loadDetails = async (targetPage = page, targetPageSize = pageSize, targetStatus = status) => {
        if (!batch) return false;
        const requestId = ++requestRef.current;
        setLoading(true);
        setDetailError("");
        setCodes([]);
        setTotal(0);
        try {
            const result = await listAdminRedeemBatchCodes(batch.id, { status: targetStatus === "all" ? undefined : targetStatus, page: targetPage, pageSize: targetPageSize });
            if (requestId !== requestRef.current) return false;
            const lastPage = Math.max(1, Math.ceil(result.total / targetPageSize));
            if (targetPage > lastPage) {
                setPage(lastPage);
                return true;
            }
            setCodes(result.codes);
            setTotal(result.total);
            setPlaintextAvailable(result.plaintextAvailable);
            setBatchSummary(result.batch);
            return true;
        } catch (error) {
            if (requestId === requestRef.current) {
                const detail = error instanceof Error ? error.message : "读取兑换码明细失败";
                setDetailError(detail);
                message.error(detail);
            }
            return false;
        } finally {
            if (requestId === requestRef.current) setLoading(false);
        }
    };

    useEffect(() => {
        void loadDetails(page, pageSize, status);
    }, [batch, page, pageSize, status]);

    const copyCode = async (code?: string) => {
        if (!code) return;
        try {
            await navigator.clipboard.writeText(code);
            message.success("兑换码已复制");
        } catch {
            message.error("复制失败，请检查浏览器剪贴板权限");
        }
    };
    const copyPage = async () => {
        const content = codes
            .map((item) => item.code)
            .filter((code): code is string => Boolean(code))
            .join("\n");
        if (!content) return;
        try {
            await navigator.clipboard.writeText(content);
            message.success("本页兑换码已复制");
        } catch {
            message.error("复制失败，请检查浏览器剪贴板权限");
        }
    };
    const disableCode = async (item: AdminRedeemCode) => {
        if (!batch || codeMutationsRef.current.has(item.id)) return;
        codeMutationsRef.current.add(item.id);
        setDisablingCodeIds((current) => new Set(current).add(item.id));
        try {
            await disableAdminRedeemCode(batch.id, item.id);
            message.success("兑换码已禁用");
        } catch (error) {
            const detail = error instanceof Error ? error.message : "禁用兑换码失败";
            if (isMutationResultUncertain(error)) message.warning({ content: `禁用结果暂时无法确认：${detail}。已刷新明细，请核对后再操作。`, duration: 6 });
            else message.error(detail);
        } finally {
            await Promise.all([loadDetails(page, pageSize, status), Promise.resolve(onBatchChanged())]);
            codeMutationsRef.current.delete(item.id);
            setDisablingCodeIds((current) => {
                const next = new Set(current);
                next.delete(item.id);
                return next;
            });
        }
    };
    const detailsMutating = disablingCodeIds.size > 0;
    const columns: ColumnsType<AdminRedeemCode> = [
        {
            title: "兑换码",
            width: 310,
            render: (_, item) => (
                <div className="flex items-center gap-2">
                    <code className="min-w-0 flex-1 truncate text-xs">{item.code || `明文不可恢复 ····${item.codeSuffix}`}</code>
                    <Button type="text" size="small" aria-label="复制兑换码" icon={<Copy className="size-3.5" />} disabled={!item.code || loading || detailsMutating} onClick={() => void copyCode(item.code)} />
                </div>
            ),
        },
        {
            title: "核销用户",
            width: 150,
            render: (_, item) =>
                item.redeemedBy ? (
                    <AdminRecordCell primary={item.redeemedDisplayName || item.redeemedUsername || item.redeemedBy} secondary={item.redeemedUsername ? `@${item.redeemedUsername}` : item.redeemedDisplayName ? item.redeemedBy : undefined} />
                ) : (
                    <span className="text-foreground/35">--</span>
                ),
        },
        { title: "核销时间", dataIndex: "redeemedAt", width: 125, render: (value?: string) => (value ? <AdminRecordTime value={value} /> : "—") },
        { title: "核销 IP", dataIndex: "redeemedIp", width: 150, align: "center", render: (value) => value || <span className="text-foreground/35">--</span> },
        { title: "状态", dataIndex: "status", width: 100, render: renderCodeStatus },
        {
            title: "操作",
            width: 90,
            align: "center",
            render: (_, item) =>
                item.status === "unused" ? (
                    <Popconfirm
                        title={`禁用尾号 ${item.codeSuffix} 的兑换码？`}
                        description={`该兑换码权益：${formatRedeemRewardSummary(item, groupNameByCode)}，禁用后无法恢复。`}
                        okText="确认禁用"
                        cancelText="取消"
                        okButtonProps={{ danger: true }}
                        onConfirm={() => disableCode(item)}
                    >
                        <Button type="text" size="small" danger disabled={detailsMutating && !disablingCodeIds.has(item.id)} loading={disablingCodeIds.has(item.id)} icon={<Ban className="size-3.5" />} aria-label="禁用兑换码" />
                    </Popconfirm>
                ) : (
                    <span className="text-xs text-foreground/35">--</span>
                ),
        },
    ];

    return (
        <AdminDrawer
            detail
            title={batchSummary ? `兑换码明细 · ${batchSummary.note || formatTime(batchSummary.createdAt)}` : "兑换码明细"}
            open={Boolean(batch)}
            onClose={() => {
                if (!detailsMutating) onClose();
            }}
            destroyOnHidden
            mask={{ closable: !detailsMutating }}
            keyboard={!detailsMutating}
            closable={detailsMutating ? false : { placement: "end" }}
            footer={
                <div className="flex justify-end gap-2">
                    <Button icon={<Copy className="size-4" />} disabled={loading || detailsMutating || !codes.some((item) => item.code)} onClick={() => void copyPage()}>
                        复制本页
                    </Button>
                    <Button type="primary" disabled={detailsMutating} onClick={onClose}>
                        关闭
                    </Button>
                </div>
            }
        >
            {!plaintextAvailable ? <div className="admin-redemption-sensitive-notice is-warning">该批次创建于加密回看功能上线前，系统当时只保存了哈希，无法恢复完整明文；核销状态和审计信息仍可查看。</div> : null}
            {batchSummary && (
                <div className="admin-record-layout">
                    <div className="space-y-5">
                        <AdminRecordFacts
                            title="批次概要"
                            entries={[
                                ["批次编号", batchSummary.id],
                                ["兑换类型", renderRedeemKindBadge(batchSummary.kind)],
                                ["单码权益", formatRedeemRewardSummary(batchSummary, groupNameByCode)],
                                ["批次备注", batchSummary.note || "未备注"],
                                ["创建时间", formatTime(batchSummary.createdAt)],
                                ["过期时间", batchSummary.expiresAt ? formatTime(batchSummary.expiresAt) : <AdminFieldTag>永久有效</AdminFieldTag>],
                                ["兑换码总数", batchSummary.count],
                                ...(normalizeRedeemKind(batchSummary.kind) === "credits" ? ([["可用能力", redeemCapabilityLabel(batchSummary.allowedCapability)]] as Array<[string, ReactNode]>) : []),
                                ["兑换限制", batchSummary.onePerUser ? "单账号限兑 1 次" : "不限账号兑换次数"],
                            ]}
                        />
                        <section className="admin-record-section">
                            <h2>状态分布</h2>
                            <BatchStatusDistribution batch={batchSummary} />
                        </section>
                    </div>
                    <section className="admin-record-section">
                        <h2>兑换码记录</h2>
                        <div className={`admin-modal-data-table-shell${detailsMutating ? " is-mutating" : ""}`}>
                            <AdminDataTable
                                toolbar={
                                    <Select<DetailStatus>
                                        aria-label="按兑换码状态筛选"
                                        className="w-32"
                                        disabled={detailsMutating}
                                        value={status}
                                        onChange={(value) => {
                                            setStatus(value);
                                            setPage(1);
                                        }}
                                        options={(Object.entries(DETAIL_STATUS_LABELS) as Array<[DetailStatus, string]>).map(([value, label]) => ({ value, label }))}
                                    />
                                }
                                toolbarActive={status !== "all"}
                                onReset={() => {
                                    if (detailsMutating) return;
                                    setStatus("all");
                                    setPage(1);
                                }}
                                table={{ className: "app-data-table", rowKey: "id", size: "small", loading, columns, dataSource: codes, pagination: false, scroll: { x: 960 } }}
                                empty={<AdminTableEmpty filtered={status !== "all"} title={detailError ? "明细读取失败" : status === "all" ? "暂无兑换码" : undefined} description={detailError || undefined} />}
                                footer={
                                    <PaginationBar
                                        alwaysShow
                                        current={page}
                                        pageSize={pageSize}
                                        total={total}
                                        onChange={(nextPage, nextSize) => {
                                            setPage(nextSize !== pageSize ? 1 : nextPage);
                                            setPageSize(nextSize);
                                        }}
                                    />
                                }
                            />
                        </div>
                    </section>
                </div>
            )}
        </AdminDrawer>
    );
}
