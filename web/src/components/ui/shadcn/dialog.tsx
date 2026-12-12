import * as React from "react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";

export const ShadcnDialog = DialogPrimitive.Root;
export const ShadcnDialogTrigger = DialogPrimitive.Trigger;
export const ShadcnDialogClose = DialogPrimitive.Close;

export const ShadcnDialogOverlay = React.forwardRef<React.ElementRef<typeof DialogPrimitive.Overlay>, React.ComponentPropsWithoutRef<typeof DialogPrimitive.Overlay>>(({ className, ...props }, ref) => (
    <DialogPrimitive.Overlay ref={ref} className={cn("fixed inset-0 z-[1100] bg-black/70 backdrop-blur-md data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0", className)} {...props} />
));
ShadcnDialogOverlay.displayName = DialogPrimitive.Overlay.displayName;

export const ShadcnDialogContent = React.forwardRef<React.ElementRef<typeof DialogPrimitive.Content>, React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & { hideClose?: boolean }>(
    ({ className, children, hideClose = false, ...props }, ref) => (
        <DialogPrimitive.Portal>
            <ShadcnDialogOverlay />
            <DialogPrimitive.Content
                ref={ref}
                className={cn(
                    "fixed left-1/2 top-1/2 z-[1110] w-[min(92vw,540px)] -translate-x-1/2 -translate-y-1/2 rounded-3xl border border-[var(--jm-border)] bg-[var(--jm-popover-bg)] p-6 text-[var(--user-ink)] shadow-[0_32px_90px_-24px_rgba(0,0,0,0.72)] backdrop-blur-2xl outline-none",
                    "data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95",
                    className,
                )}
                {...props}
            >
                {children}
                {!hideClose ? (
                    <DialogPrimitive.Close
                        aria-label="关闭"
                        className="absolute right-4 top-4 inline-flex size-8 items-center justify-center rounded-full border border-transparent text-[var(--user-ink-muted)] transition hover:border-[var(--jm-border)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                    >
                        <X className="size-4" />
                    </DialogPrimitive.Close>
                ) : null}
            </DialogPrimitive.Content>
        </DialogPrimitive.Portal>
    ),
);
ShadcnDialogContent.displayName = DialogPrimitive.Content.displayName;

export const ShadcnDialogTitle = DialogPrimitive.Title;
export const ShadcnDialogDescription = DialogPrimitive.Description;
