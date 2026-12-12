import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

export const badgeVariants = cva("inline-flex items-center gap-1 rounded-md font-medium leading-none tracking-tight select-none", {
    variants: {
        variant: {
            default: "bg-[var(--jm-surface-hover)] text-[var(--user-ink-muted)] border border-[var(--jm-border)] px-2 py-1 text-xs",
            outline: "bg-transparent text-[var(--user-ink-muted)] border border-[var(--jm-border)] px-2 py-1 text-xs",
            cyan: "bg-[#122638] text-[#60c2ff] border border-[#1d3c57] px-2 py-1 text-[11px]",
            lime: "bg-[#1a2e16] text-[#86efac] border border-[#274621] px-2 py-1 text-[11px]",
            neutral: "bg-[var(--jm-surface-hover)] text-[var(--user-ink)] border border-[var(--jm-border)] px-2 py-1 text-[11px]",
            accent: "bg-[#122638] text-[#7dd3fc] border border-[#1d3c57] px-2.5 py-1 text-xs",
            success: "bg-emerald-950/80 text-emerald-300 border border-emerald-700/40 px-2 py-1 text-[11px]",
            amber: "bg-[#342110] text-[#f5a44d] border border-[#523519] px-2 py-1 text-[11px]",
        },
    },
    defaultVariants: {
        variant: "neutral",
    },
});

export interface ShadcnBadgeProps extends React.HTMLAttributes<HTMLSpanElement>, VariantProps<typeof badgeVariants> {}

export function ShadcnBadge({ className, variant, ...props }: ShadcnBadgeProps) {
    return <span className={cn(badgeVariants({ variant, className }))} {...props} />;
}
