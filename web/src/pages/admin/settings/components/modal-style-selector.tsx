import { Check, Eye, Sparkles } from "lucide-react";
import { useState } from "react";
import { Button } from "antd";

import { MODAL_STYLE_OPTIONS, modalStyleOption, type ModalStyleId } from "@/lib/modal-styles";
import { ShadcnButton, ShadcnDialog, ShadcnDialogContent, ShadcnDialogDescription, ShadcnDialogTitle } from "@/components/ui/shadcn";
import { cn } from "@/lib/utils";

type ModalStyleSelectorProps = {
    value: ModalStyleId;
    disabled?: boolean;
    onChange: (next: ModalStyleId) => void;
};

/**
 * 后台「站点及外观 → 皮肤主题」里的全站统一弹窗风格选择器。
 * 选中卡片会实时预览当前浏览器的弹窗外观，点击页面顶部「保存修改」后同步全站所有用户。
 */
export function ModalStyleSelector({ value, disabled = false, onChange }: ModalStyleSelectorProps) {
    const [sampleOpen, setSampleOpen] = useState(false);
    const activeOption = modalStyleOption(value);

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-foreground/[0.02] px-4 py-3">
                <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
                        <span>
                            当前选中：方案 {activeOption.code} · {activeOption.name}
                        </span>
                        {activeOption.recommended ? (
                            <span className="inline-flex items-center gap-1 rounded-full border border-sky-400/30 bg-sky-400/12 px-2 py-0.5 text-[11px] font-medium text-sky-400">
                                <Sparkles className="size-3" aria-hidden="true" />
                                默认推荐
                            </span>
                        ) : null}
                    </div>
                    <p className="mt-0.5 text-xs text-foreground/55">全站所有弹窗（更新日志、切换空间、系统公告、团队邀请、画布工具与后台确认框）自动共用同一套壳层与动效；选好后记得点顶部「保存修改」让全站用户生效。</p>
                </div>
                <Button icon={<Eye className="size-4" />} disabled={disabled} onClick={() => setSampleOpen(true)}>
                    打开真弹窗试看
                </Button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4" role="radiogroup" aria-label="全局弹窗风格">
                {MODAL_STYLE_OPTIONS.map((option) => {
                    const selected = option.id === value;
                    return (
                        <button
                            key={option.id}
                            type="button"
                            role="radio"
                            aria-checked={selected}
                            disabled={disabled}
                            onClick={() => onChange(option.id)}
                            className={cn(
                                "group relative flex flex-col gap-3 rounded-xl border p-3 text-left transition-all cursor-pointer disabled:cursor-not-allowed disabled:opacity-60",
                                selected ? "border-sky-400/75 bg-sky-400/[0.06] ring-2 ring-sky-400/25" : "border-border/80 bg-foreground/[0.015] hover:border-foreground/25 hover:bg-foreground/[0.03]",
                            )}
                        >
                            {/* 独立暗黑微缩画布预览：精准还原该风格在暗黑站内的真实边界与质感 */}
                            <div className="hb-modal-thumb-stage" data-preview-style={option.id} aria-hidden="true">
                                <div className="hb-modal-thumb-shell">
                                    <div className="hb-modal-thumb-header">
                                        <span className="hb-modal-thumb-dot" />
                                        <span className="hb-modal-thumb-title" />
                                        <span className="hb-modal-thumb-close">×</span>
                                    </div>
                                    <div className="hb-modal-thumb-body">
                                        <div className="hb-modal-thumb-row is-active">
                                            <span className="hb-modal-thumb-bar w-14" />
                                            <span className="hb-modal-thumb-bar w-5 opacity-60" />
                                        </div>
                                        <div className="hb-modal-thumb-row">
                                            <span className="hb-modal-thumb-bar w-10 opacity-50" />
                                            <span className="hb-modal-thumb-bar w-4 opacity-30" />
                                        </div>
                                    </div>
                                </div>
                            </div>

                            <div className="min-w-0 flex-1 space-y-1">
                                <div className="flex items-center justify-between gap-2">
                                    <span className="truncate text-sm font-semibold text-foreground">
                                        方案 {option.code} · {option.name}
                                    </span>
                                    <span className={cn("grid size-5 shrink-0 place-items-center rounded-full border transition-colors", selected ? "border-sky-400 bg-sky-400 text-slate-950" : "border-border text-transparent")}>
                                        <Check className="size-3" strokeWidth={2.75} />
                                    </span>
                                </div>
                                <div className="text-[11px] font-medium text-foreground/65">{option.tagline}</div>
                                <p className="text-xs leading-relaxed text-foreground/50">{option.description}</p>
                            </div>
                        </button>
                    );
                })}
            </div>

            <ShadcnDialog open={sampleOpen} onOpenChange={setSampleOpen}>
                <ShadcnDialogContent className="max-w-[520px] p-0 overflow-hidden">
                    <div className="hb-modal-header">
                        <div className="min-w-0 pr-8">
                            <ShadcnDialogTitle className="text-base font-semibold">
                                方案 {activeOption.code} · {activeOption.name}
                            </ShadcnDialogTitle>
                            <ShadcnDialogDescription className="mt-0.5 text-xs text-muted-foreground">{activeOption.tagline}（全站弹窗统一使用此壳层与动效）</ShadcnDialogDescription>
                        </div>
                    </div>
                    <div className="space-y-3 px-6 py-5">
                        <div className="rounded-xl border border-border/80 bg-foreground/[0.03] p-3.5 text-xs leading-relaxed text-muted-foreground">{activeOption.description}</div>
                        <div className="flex flex-wrap gap-2">
                            {MODAL_STYLE_OPTIONS.map((item) => (
                                <ShadcnButton key={item.id} size="xs" variant={item.id === value ? "primary" : "outline"} onClick={() => onChange(item.id)}>
                                    切换至方案 {item.code} · {item.name}
                                </ShadcnButton>
                            ))}
                        </div>
                    </div>
                    <div className="hb-modal-footer">
                        <span className="mr-auto text-xs text-muted-foreground">点击外侧遮罩或按 ESC 均可顺滑关闭</span>
                        <ShadcnButton size="sm" variant="primary" onClick={() => setSampleOpen(false)}>
                            关闭预览
                        </ShadcnButton>
                    </div>
                </ShadcnDialogContent>
            </ShadcnDialog>
        </div>
    );
}
