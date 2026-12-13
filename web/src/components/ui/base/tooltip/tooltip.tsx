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
 * - 启用的原生/自定义交互控件直接作为唯一聚焦目标（保留显式 tabIndex，未指定时补齐 tabIndex={0}）；禁用/纯展示内容用无焦点 span 承接悬停。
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
    const directTrigger =
        child && child.type !== Fragment && !child.props.disabled && !child.props.loading && (typeof child.type !== "string" || ["button", "a", "input", "select", "textarea", "summary"].includes(child.type) || child.props.tabIndex !== undefined);
    const position = PLACEMENT_MAP[placement];

    return (
        <TooltipPrimitive.Provider delayDuration={delay} skipDelayDuration={300}>
            <TooltipPrimitive.Root>
                {directTrigger ? (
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
