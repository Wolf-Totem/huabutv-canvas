import * as React from "react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";
import { ShadcnDialogOverlay } from "./dialog";

export function ShadcnDrawer({
    open,
    onOpenChange,
    side = "right",
    title,
    description,
    headerExtra,
    children,
    className,
    bodyClassName,
    width,
    hideClose = false,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    side?: "right" | "left";
    title?: React.ReactNode;
    description?: React.ReactNode;
    headerExtra?: React.ReactNode;
    children: React.ReactNode;
    className?: string;
    bodyClassName?: string;
    width?: number | string;
    hideClose?: boolean;
}) {
    const resolvedWidth = typeof width === "number" ? `${width}px` : width;
    return (
        <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
            <DialogPrimitive.Portal>
                <ShadcnDialogOverlay />
                <DialogPrimitive.Content
                    style={resolvedWidth ? { width: `min(94vw, ${resolvedWidth})` } : undefined}
                    className={cn(
                        "fixed inset-y-0 z-[1120] flex w-[min(94vw,440px)] flex-col border-[var(--jm-border)] bg-[var(--jm-popover-bg)] text-[var(--user-ink)] shadow-[0_32px_90px_-24px_rgba(0,0,0,0.82)] backdrop-blur-2xl outline-none",
                        side === "right" ? "right-0 border-l" : "left-0 border-r",
                        className,
                    )}
                >
                    {title || headerExtra || !hideClose ? (
                        <header className="flex shrink-0 items-center justify-between gap-3 border-b border-[var(--jm-border)] px-5 py-4">
                            <div className="min-w-0 flex-1">
                                {title ? <DialogPrimitive.Title className="truncate text-base font-semibold text-[var(--user-ink)]">{title}</DialogPrimitive.Title> : <DialogPrimitive.Title className="sr-only">抽屉面板</DialogPrimitive.Title>}
                                {description ? (
                                    <DialogPrimitive.Description className="mt-0.5 text-xs text-[var(--user-ink-soft)]">{description}</DialogPrimitive.Description>
                                ) : (
                                    <DialogPrimitive.Description className="sr-only">面板详情</DialogPrimitive.Description>
                                )}
                            </div>
                            <div className="flex shrink-0 items-center gap-2">
                                {headerExtra}
                                {!hideClose ? (
                                    <DialogPrimitive.Close
                                        aria-label="关闭"
                                        className="inline-flex size-8 items-center justify-center rounded-full border border-transparent text-[var(--user-ink-muted)] transition hover:border-[var(--jm-border)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                                    >
                                        <X className="size-4" />
                                    </DialogPrimitive.Close>
                                ) : null}
                            </div>
                        </header>
                    ) : (
                        <>
                            <DialogPrimitive.Title className="sr-only">抽屉面板</DialogPrimitive.Title>
                            <DialogPrimitive.Description className="sr-only">面板详情</DialogPrimitive.Description>
                        </>
                    )}
                    <div className={cn("min-h-0 flex-1 overflow-y-auto px-5 py-4", bodyClassName)}>{children}</div>
                </DialogPrimitive.Content>
            </DialogPrimitive.Portal>
        </DialogPrimitive.Root>
    );
}
