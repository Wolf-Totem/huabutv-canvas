import * as React from "react";
import * as DropdownMenuPrimitive from "@radix-ui/react-dropdown-menu";
import * as TabsPrimitive from "@radix-ui/react-tabs";
import * as TooltipPrimitive from "@radix-ui/react-tooltip";
import { cn } from "@/lib/utils";

export const ShadcnDropdownMenu = DropdownMenuPrimitive.Root;
export const ShadcnDropdownMenuTrigger = DropdownMenuPrimitive.Trigger;

export const ShadcnDropdownMenuContent = React.forwardRef<React.ComponentRef<typeof DropdownMenuPrimitive.Content>, React.ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Content>>(({ className, sideOffset = 6, ...props }, ref) => (
    <DropdownMenuPrimitive.Portal>
        <DropdownMenuPrimitive.Content
            ref={ref}
            sideOffset={sideOffset}
            className={cn(
                "z-[1200] min-w-[180px] overflow-hidden rounded-2xl border border-[var(--jm-border-strong)] bg-[var(--jm-popover-bg)] p-1.5 text-[var(--user-ink)] shadow-[0_20px_50px_-16px_rgba(0,0,0,0.65)] backdrop-blur-2xl outline-none",
                className,
            )}
            {...props}
        />
    </DropdownMenuPrimitive.Portal>
));
ShadcnDropdownMenuContent.displayName = "ShadcnDropdownMenuContent";

export const ShadcnDropdownMenuItem = React.forwardRef<React.ComponentRef<typeof DropdownMenuPrimitive.Item>, React.ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Item> & { destructive?: boolean }>(({ className, destructive, ...props }, ref) => (
    <DropdownMenuPrimitive.Item
        ref={ref}
        className={cn(
            "relative flex cursor-pointer select-none items-center gap-2 rounded-xl px-2.5 py-2 text-xs font-medium outline-none transition-colors focus:bg-[var(--jm-surface-hover)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45",
            destructive ? "text-red-400 focus:bg-red-500/12 focus:text-red-300" : "text-[var(--user-ink)]",
            className,
        )}
        {...props}
    />
));
ShadcnDropdownMenuItem.displayName = "ShadcnDropdownMenuItem";

export const ShadcnDropdownMenuSeparator = React.forwardRef<React.ComponentRef<typeof DropdownMenuPrimitive.Separator>, React.ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Separator>>(({ className, ...props }, ref) => (
    <DropdownMenuPrimitive.Separator ref={ref} className={cn("my-1 h-px bg-[var(--jm-border)]", className)} {...props} />
));
ShadcnDropdownMenuSeparator.displayName = "ShadcnDropdownMenuSeparator";

export const ShadcnTabs = TabsPrimitive.Root;

export const ShadcnTabsList = React.forwardRef<React.ComponentRef<typeof TabsPrimitive.List>, React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>>(({ className, ...props }, ref) => (
    <TabsPrimitive.List ref={ref} className={cn("inline-flex items-center gap-1 rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] p-1", className)} {...props} />
));
ShadcnTabsList.displayName = "ShadcnTabsList";

export const ShadcnTabsTrigger = React.forwardRef<React.ComponentRef<typeof TabsPrimitive.Trigger>, React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>>(({ className, ...props }, ref) => (
    <TabsPrimitive.Trigger
        ref={ref}
        className={cn(
            "inline-flex items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium text-[var(--user-ink-muted)] transition-all cursor-pointer data-[state=active]:bg-[var(--jm-accent-soft)] data-[state=active]:text-[var(--jm-accent)] data-[state=active]:shadow-xs",
            className,
        )}
        {...props}
    />
));
ShadcnTabsTrigger.displayName = "ShadcnTabsTrigger";

export const ShadcnTabsContent = TabsPrimitive.Content;

export const ShadcnTooltipProvider = TooltipPrimitive.Provider;
export const ShadcnTooltip = TooltipPrimitive.Root;
export const ShadcnTooltipTrigger = TooltipPrimitive.Trigger;

export const ShadcnTooltipContent = React.forwardRef<React.ComponentRef<typeof TooltipPrimitive.Content>, React.ComponentPropsWithoutRef<typeof TooltipPrimitive.Content>>(({ className, sideOffset = 6, ...props }, ref) => (
    <TooltipPrimitive.Portal>
        <TooltipPrimitive.Content
            ref={ref}
            sideOffset={sideOffset}
            className={cn("z-[1300] max-w-xs rounded-xl border border-[var(--jm-border-strong)] bg-[var(--jm-popover-bg)] px-2.5 py-1.5 text-xs text-[var(--user-ink)] shadow-lg backdrop-blur-xl", className)}
            {...props}
        />
    </TooltipPrimitive.Portal>
));
ShadcnTooltipContent.displayName = "ShadcnTooltipContent";

export function ShadcnSimpleTooltip({ title, side = "top", delayDuration = 240, children }: { title?: React.ReactNode; side?: "top" | "right" | "bottom" | "left"; delayDuration?: number; children: React.ReactElement }) {
    if (!title) return children;
    const safeDirect = typeof children.type === "string" || (children.type as { displayName?: string } | null)?.displayName === "ShadcnButton" || (children.type as { displayName?: string } | null)?.displayName === "IconButton";
    return (
        <TooltipPrimitive.Provider delayDuration={delayDuration}>
            <TooltipPrimitive.Root>
                {safeDirect ? (
                    <TooltipPrimitive.Trigger asChild>{children}</TooltipPrimitive.Trigger>
                ) : (
                    <TooltipPrimitive.Trigger asChild>
                        <span className="inline-flex">{children}</span>
                    </TooltipPrimitive.Trigger>
                )}
                <ShadcnTooltipContent side={side}>{title}</ShadcnTooltipContent>
            </TooltipPrimitive.Root>
        </TooltipPrimitive.Provider>
    );
}
