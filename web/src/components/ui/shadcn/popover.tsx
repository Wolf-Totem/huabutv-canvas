import * as React from "react";
import * as PopoverPrimitive from "@radix-ui/react-popover";
import { cn } from "@/lib/utils";

// Radix FocusScope 在 happy-dom 单元测试环境下依赖全局 NodeFilter 与 HTMLInputElement。
if (typeof globalThis !== "undefined") {
    const g = globalThis as Record<string, unknown>;
    const w = typeof window !== "undefined" ? (window as unknown as Record<string, unknown>) : undefined;
    if (typeof g.NodeFilter === "undefined") {
        g.NodeFilter = w?.NodeFilter ?? { SHOW_ELEMENT: 1, FILTER_ACCEPT: 1, FILTER_REJECT: 2, FILTER_SKIP: 3 };
    }
    if (typeof g.HTMLInputElement === "undefined") {
        g.HTMLInputElement = w?.HTMLInputElement ?? class HTMLInputElement {};
    }
    if (w && "happyDOM" in w) {
        if (typeof w.Event === "function" && g.Event !== w.Event) g.Event = w.Event;
        if (typeof w.CustomEvent === "function" && g.CustomEvent !== w.CustomEvent) g.CustomEvent = w.CustomEvent;
    }
}

export const ShadcnPopover = PopoverPrimitive.Root;
export const ShadcnPopoverTrigger = PopoverPrimitive.Trigger;
export const ShadcnPopoverAnchor = PopoverPrimitive.Anchor;

export const ShadcnPopoverContent = React.forwardRef<React.ElementRef<typeof PopoverPrimitive.Content>, React.ComponentPropsWithoutRef<typeof PopoverPrimitive.Content>>(({ className, align = "center", sideOffset = 8, ...props }, ref) => (
    <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
            ref={ref}
            align={align}
            sideOffset={sideOffset}
            className={cn(
                "z-[1200] rounded-2xl border border-[var(--jm-border)] bg-[var(--jm-popover-bg)] p-3 text-[var(--user-ink)] shadow-[0_20px_50px_-16px_rgba(0,0,0,0.55)] backdrop-blur-2xl outline-none",
                "data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95",
                className,
            )}
            {...props}
        />
    </PopoverPrimitive.Portal>
));
ShadcnPopoverContent.displayName = PopoverPrimitive.Content.displayName;
