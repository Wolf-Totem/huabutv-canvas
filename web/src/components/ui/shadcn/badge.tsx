import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva("inline-flex items-center gap-1 rounded-full font-semibold leading-none tracking-tight select-none", {
    variants: {
        variant: {
            cyan: "bg-[#06d6e8]/15 text-[#22e5f5] border border-[#06d6e8]/30 px-2 py-0.5 text-[10px]",
            lime: "bg-[#c8f53b] text-[#091104] px-1.5 py-0.5 text-[10px] shadow-sm",
            neutral: "bg-[var(--jm-surface-hover)] text-[var(--user-ink-muted)] border border-[var(--jm-border)] px-2 py-0.5 text-[11px]",
            accent: "bg-gradient-to-r from-[#06d6e8]/20 to-[#3b82f6]/20 text-[#67e8f9] border border-[#06d6e8]/35 px-2.5 py-1 text-[11px]",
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
