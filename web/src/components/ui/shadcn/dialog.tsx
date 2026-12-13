import * as React from "react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";

// Radix FocusScope 在 happy-dom 单元测试环境下依赖全局 NodeFilter、HTMLInputElement 与 MutationObserver。
if (typeof globalThis !== "undefined") {
    const g = globalThis as Record<string, unknown>;
    const w = typeof window !== "undefined" ? (window as unknown as Record<string, unknown>) : undefined;
    if (typeof g.NodeFilter === "undefined") {
        g.NodeFilter = w?.NodeFilter ?? { SHOW_ELEMENT: 1, FILTER_ACCEPT: 1, FILTER_REJECT: 2, FILTER_SKIP: 3 };
    }
    if (typeof g.HTMLInputElement === "undefined") {
        g.HTMLInputElement = w?.HTMLInputElement ?? class HTMLInputElement {};
    }
    if (typeof g.MutationObserver === "undefined") {
        g.MutationObserver =
            w?.MutationObserver ??
            class MutationObserver {
                observe() {}
                disconnect() {}
                takeRecords() {
                    return [];
                }
            };
    }
}

export const ShadcnDialog = DialogPrimitive.Root;
export const ShadcnDialogTrigger = DialogPrimitive.Trigger;
export const ShadcnDialogClose = DialogPrimitive.Close;

export const ShadcnDialogOverlay = React.forwardRef<React.ElementRef<typeof DialogPrimitive.Overlay>, React.ComponentPropsWithoutRef<typeof DialogPrimitive.Overlay>>(({ className, ...props }, ref) => (
    <DialogPrimitive.Overlay ref={ref} className={cn("fixed inset-0 z-[1100] bg-black/70 backdrop-blur-md data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0", className)} {...props} />
));
ShadcnDialogOverlay.displayName = DialogPrimitive.Overlay.displayName;

export const ShadcnDialogContent = React.forwardRef<React.ElementRef<typeof DialogPrimitive.Content>, React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & { hideClose?: boolean; closable?: boolean }>(
    ({ className, children, hideClose = false, closable = true, onEscapeKeyDown, onInteractOutside, ...props }, ref) => {
        const preventClose = closable === false;
        const shouldHideClose = hideClose || preventClose;
        return (
            <DialogPrimitive.Portal>
                <ShadcnDialogOverlay />
                <DialogPrimitive.Content
                    ref={ref}
                    onEscapeKeyDown={(event) => {
                        if (preventClose) event.preventDefault();
                        onEscapeKeyDown?.(event);
                    }}
                    onInteractOutside={(event) => {
                        if (preventClose) event.preventDefault();
                        onInteractOutside?.(event);
                    }}
                    className={cn(
                        "fixed left-1/2 top-1/2 z-[1110] w-[min(92vw,540px)] -translate-x-1/2 -translate-y-1/2 rounded-3xl border border-[var(--jm-border)] bg-[var(--jm-popover-bg)] p-6 text-[var(--user-ink)] shadow-[0_32px_90px_-24px_rgba(0,0,0,0.72)] backdrop-blur-2xl outline-none",
                        "data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95",
                        className,
                    )}
                    {...props}
                >
                    {children}
                    {!shouldHideClose ? (
                        <DialogPrimitive.Close
                            aria-label="关闭"
                            className="absolute right-4 top-4 inline-flex size-8 items-center justify-center rounded-full border border-transparent text-[var(--user-ink-muted)] transition hover:border-[var(--jm-border)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                        >
                            <X className="size-4" />
                        </DialogPrimitive.Close>
                    ) : null}
                </DialogPrimitive.Content>
            </DialogPrimitive.Portal>
        );
    },
);
ShadcnDialogContent.displayName = DialogPrimitive.Content.displayName;

export const ShadcnDialogTitle = DialogPrimitive.Title;
export const ShadcnDialogDescription = DialogPrimitive.Description;
