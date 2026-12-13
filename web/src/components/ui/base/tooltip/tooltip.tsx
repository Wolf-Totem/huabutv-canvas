import { Fragment, isValidElement, type ReactNode } from "react";
import * as TooltipPrimitive from "@radix-ui/react-tooltip";

import { cn } from "@/lib/utils";

// Radix Tooltip 在 happy-dom 单元测试环境下通过全局 CustomEvent 向 document 派发联动事件；
// 当测试脚本只挂载 window/document 而未同步 CustomEvent 时，对齐为同一套事件构造函数避免报错。
if (typeof window !== "undefined" && "happyDOM" in window) {
    const g = globalThis as Record<string, unknown>;
    const w = window as unknown as Record<string, unknown>;
    if (typeof w.Event === "function" && g.Event !== w.Event) g.Event = w.Event;
    if (typeof w.CustomEvent === "function" && g.CustomEvent !== w.CustomEvent) g.CustomEvent = w.CustomEvent;
}

/**
 * Tooltip — 气泡提示（统一收敛至 Radix UI Tooltip，对齐 shadcn/ui 地基）。
 *
 * - API 兼容 8 向 placement（top / topLeft / topRight / bottom / bottomLeft / bottomRight / left / right），title 为空时不渲染浮层。
 * - 样式消费语义 token：bg-surface-strong + text-foreground + border-border hairline。
 * - 仅对确定把 ref 透传给真实 DOM 节点的原生交互控件或白名单按钮使用 `asChild` 直接透传；
 *   对第三方复合控件（如 AntD InputNumber/Select 等使用 useImperativeHandle 返回新对象的组件）统一用真实 DOM span 承接，
 *   从根源杜绝 React 19 + Radix composeRefs 触发无限 setState 循环（React error #185）。
 */

export type TooltipPlacement = "top" | "topLeft" | "topRight" | "bottom" | "bottomLeft" | "bottomRight" | "left" | "right";

type RadixPlacement = {
    side: "top" | "bottom" | "left" | "right";
    align: "start" | "center" | "end";
};

const PLACEMENT_MAP: Record<TooltipPlacement, RadixPlacement> = {
    top: { side: "top", align: "center" },
    topLeft: { side: "top", align: "start" },
    topRight: { side: "top", align: "end" },
    bottom: { side: "bottom", align: "center" },
    bottomLeft: { side: "bottom", align: "start" },
    bottomRight: { side: "bottom", align: "end" },
    left: { side: "left", align: "center" },
    right: { side: "right", align: "center" },
};

const NATIVE_FOCUSABLE_TAGS = new Set(["button", "a", "input", "select", "textarea", "summary"]);
const SAFE_DIRECT_TRIGGER_DISPLAY_NAMES = new Set(["IconButton", "ShadcnButton"]);

function canAttachDomRefDirectly(child: React.ReactElement<{ disabled?: boolean; loading?: boolean; tabIndex?: number }>): boolean {
    if (child.type === Fragment || child.props.disabled || child.props.loading) return false;
    if (typeof child.type === "string") {
        return NATIVE_FOCUSABLE_TAGS.has(child.type) || child.props.tabIndex !== undefined;
    }
    const displayName = (child.type as { displayName?: string } | null)?.displayName;
    return typeof displayName === "string" && SAFE_DIRECT_TRIGGER_DISPLAY_NAMES.has(displayName);
}

export interface TooltipProps {
    title?: ReactNode;
    placement?: TooltipPlacement;
    /** 首次悬停延迟 ms（默认 500）。短窗口内切换相邻提示免等待。 */
    delay?: number;
    className?: string;
    children: ReactNode;
}

export function Tooltip({ title, placement = "top", delay = 500, className, children }: TooltipProps) {
    if (!title) return <>{children}</>;
    const child = isValidElement<{ disabled?: boolean; loading?: boolean; tabIndex?: number }>(children) ? children : null;
    const directTrigger = child ? canAttachDomRefDirectly(child) : false;
    const position = PLACEMENT_MAP[placement];

    return (
        <TooltipPrimitive.Provider delayDuration={delay} skipDelayDuration={300}>
            <TooltipPrimitive.Root>
                {directTrigger && child ? (
                    <TooltipPrimitive.Trigger asChild tabIndex={child.props.tabIndex ?? 0}>
                        {child}
                    </TooltipPrimitive.Trigger>
                ) : (
                    <TooltipPrimitive.Trigger asChild>
                        <span className="inline-flex">{children}</span>
                    </TooltipPrimitive.Trigger>
                )}
                <TooltipPrimitive.Portal>
                    <TooltipPrimitive.Content
                        side={position.side}
                        align={position.align}
                        sideOffset={8}
                        className={cn(
                            "z-[var(--z-tooltip)] max-w-64 rounded-md border border-border bg-surface-strong px-2 py-1 text-xs leading-relaxed text-foreground shadow-md",
                            "animate-in fade-in-0 zoom-in-95 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 motion-reduce:animate-none",
                            className,
                        )}
                    >
                        {title}
                    </TooltipPrimitive.Content>
                </TooltipPrimitive.Portal>
            </TooltipPrimitive.Root>
        </TooltipPrimitive.Provider>
    );
}
