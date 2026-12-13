import { Button } from "antd";
import type { ReactNode } from "react";

import { AppModal } from "@/components/ui/product/app-modal";
import type { EcommerceDraft, EcommerceReferenceRole } from "@/services/api/ecommerce";
import type { GenerationTask } from "@/services/api/task-center";

export const referenceRoles: Array<[EcommerceReferenceRole, string]> = [
    ["primary", "商品主图"],
    ["detail", "细节参考"],
    ["sku", "SKU 参考"],
    ["style", "风格参考"],
    ["logo", "品牌 Logo"],
    ["package", "包装图"],
    ["competitor", "竞品参考"],
    ["model", "模特参考"],
];

export const terminal = (status: GenerationTask["status"]) => ["succeeded", "failed", "cancelled"].includes(status);

// 从创意方向的规划上下文里摘取简短知识规则（最多 12 条，每条最多 120 字）。
export function commerceKnowledgeRules(context: unknown): string {
    const items = (context as { knowledgeContext?: Array<{ title?: string; content?: string }> } | null)?.knowledgeContext;
    if (!Array.isArray(items)) return "";
    return items
        .slice(0, 12)
        .map((item) => (item.content || item.title || "").trim().slice(0, 120))
        .filter(Boolean)
        .join("；");
}

export function ratioPreview(value: string) {
    const parts = value.split(/[:x×]/).map(Number);
    const ratio = parts.length === 2 && parts.every((part) => Number.isFinite(part) && part > 0) ? parts[0] / parts[1] : 1;
    return { width: Math.max(9, Math.round(ratio >= 1 ? 22 : 22 * ratio)), height: Math.max(9, Math.round(ratio >= 1 ? 22 / ratio : 22)) };
}

export const errorText = (cause: unknown) => (cause instanceof Error ? cause.message : "操作失败，请稍后重试");

export const mergeTaskAssets = (incoming: GenerationTask, previous?: GenerationTask): GenerationTask => ({
    ...incoming,
    outputs: incoming.outputs?.map((output) => ({ ...output, materializedAssetId: output.materializedAssetId || previous?.outputs?.find((item) => item.outputIndex === output.outputIndex)?.materializedAssetId })) || previous?.outputs,
});

// 创作面板里的一个区块：标题 + 可选说明，区块之间只用细分隔线，不再套卡片。
export function ComposerBlock({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
    return (
        <section className="ecs-block" aria-label={title}>
            <header>
                <h3>{title}</h3>
                {hint ? <span>{hint}</span> : null}
            </header>
            {children}
        </section>
    );
}

export function EcommerceConfirmModal({
    open,
    creationMode,
    confirmAction,
    selectedQuickType,
    platformLabel,
    languageLabel,
    modelLabel,
    requestedCount,
    draft,
    ratioText,
    skipConfirm,
    estimate,
    agentEstimate,
    disableConfirm,
    onSkipConfirmChange,
    onCancel,
    onConfirm,
}: {
    open: boolean;
    creationMode: "direct" | "ai";
    confirmAction: "quick" | "plan";
    selectedQuickType: string;
    platformLabel: string;
    languageLabel: string;
    modelLabel: string;
    requestedCount: number;
    draft: EcommerceDraft;
    ratioText: string;
    skipConfirm: boolean;
    estimate: number | null;
    agentEstimate: number;
    disableConfirm: boolean;
    onSkipConfirmChange: (checked: boolean) => void;
    onCancel: () => void;
    onConfirm: () => void;
}) {
    return (
        <AppModal title="确认生成配置" open={open} onCancel={onCancel} footer={null} width={560} className="commerce-confirm-modal" centered>
            <p className="commerce-confirm-caption">
                {creationMode === "direct" ? "确认后按下面的设置直接出图。" : confirmAction === "plan" ? "确认后跳过选方向，直接写出整套图片方案；方案出来后先审阅，再确认出图。" : "确认后先识别商品并推荐 4 套视觉方向；选定一套后自动策划并出图。"}
            </p>
            <div className="commerce-confirm-grid">
                {[
                    ["创作类型", selectedQuickType],
                    ["电商平台", platformLabel],
                    ["语言", languageLabel],
                    ["生图模型", modelLabel],
                    ["图片张数", `${requestedCount} 张`],
                    ["画面文本", draft.noText ? "无文本" : "有文本"],
                    ["画面模特", draft.modelEnabled ? "使用模特" : "智能匹配"],
                    ["尺寸 / 比例", ratioText],
                    ["清晰度", draft.resolution.toUpperCase()],
                ].map(([label, value]) => (
                    <div key={label}>
                        <span>{label}</span>
                        <strong>{value}</strong>
                    </div>
                ))}
            </div>
            <label className="commerce-confirm-skip">
                <input type="checkbox" checked={skipConfirm} onChange={(event) => onSkipConfirmChange(event.target.checked)} />
                <span>下次不再弹出确认窗</span>
            </label>
            <div className="commerce-confirm-footer">
                <span>
                    预估消耗 <strong>{estimate === null ? new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 3 }).format(agentEstimate) : new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 3 }).format(estimate)}</strong> 积分
                    {estimate === null ? "起 · 图片费用按识别屏数另行报价" : ""}
                </span>
                <Button onClick={onCancel}>取消</Button>
                <Button type="primary" onClick={onConfirm} disabled={disableConfirm}>
                    {creationMode === "direct" ? "确认并出图" : confirmAction === "plan" ? "确认并策划" : "确认并开始"}
                </Button>
            </div>
        </AppModal>
    );
}
