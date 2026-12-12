import * as React from "react";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";

const sizeMap = {
    xs: "size-3.5",
    sm: "size-4",
    md: "size-5",
    lg: "size-7",
} as const;

export function ShadcnSpinner({ size = "md", label, className }: { size?: keyof typeof sizeMap; label?: React.ReactNode; className?: string }) {
    return (
        <span className={cn("inline-flex items-center justify-center gap-2 text-[var(--user-ink-muted)]", className)} role="status" aria-live="polite">
            <Loader2 className={cn("animate-spin text-[var(--user-ink)]", sizeMap[size])} aria-hidden="true" />
            {label ? <span className="text-xs font-medium">{label}</span> : null}
        </span>
    );
}
