import * as React from "react";
import { AlertCircle, CheckCircle2, Info, TriangleAlert, X } from "lucide-react";
import { cn } from "@/lib/utils";

export type ShadcnAlertTone = "info" | "success" | "warning" | "error";

const toneStyles: Record<ShadcnAlertTone, string> = {
    info: "border-cyan-500/30 bg-cyan-500/10 text-[var(--user-ink)]",
    success: "border-emerald-500/30 bg-emerald-500/10 text-[var(--user-ink)]",
    warning: "border-amber-500/30 bg-amber-500/10 text-[var(--user-ink)]",
    error: "border-red-500/35 bg-red-500/12 text-[var(--user-ink)]",
};

function AlertIcon({ tone }: { tone: ShadcnAlertTone }) {
    switch (tone) {
        case "success":
            return <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-emerald-400" aria-hidden="true" />;
        case "warning":
            return <TriangleAlert className="mt-0.5 size-4 shrink-0 text-amber-400" aria-hidden="true" />;
        case "error":
            return <AlertCircle className="mt-0.5 size-4 shrink-0 text-red-400" aria-hidden="true" />;
        default:
            return <Info className="mt-0.5 size-4 shrink-0 text-cyan-400" aria-hidden="true" />;
    }
}

export function ShadcnAlert({
    tone = "info",
    title,
    description,
    action,
    closable,
    onClose,
    className,
}: {
    tone?: ShadcnAlertTone;
    title?: React.ReactNode;
    description?: React.ReactNode;
    action?: React.ReactNode;
    closable?: boolean;
    onClose?: () => void;
    className?: string;
}) {
    const [closed, setClosed] = React.useState(false);
    if (closed) return null;
    return (
        <div role="alert" className={cn("flex items-start gap-2.5 rounded-2xl border px-3.5 py-2.5 text-xs leading-relaxed", toneStyles[tone], className)}>
            <AlertIcon tone={tone} />
            <div className="min-w-0 flex-1 space-y-0.5">
                {title ? <div className="font-medium text-[var(--user-ink)]">{title}</div> : null}
                {description ? <div className="text-[var(--user-ink-muted)]">{description}</div> : null}
            </div>
            {action ? <div className="shrink-0">{action}</div> : null}
            {closable ? (
                <button
                    type="button"
                    aria-label="关闭提示"
                    onClick={() => {
                        setClosed(true);
                        onClose?.();
                    }}
                    className="grid size-6 shrink-0 place-items-center rounded-lg text-[var(--user-ink-soft)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                >
                    <X className="size-3.5" />
                </button>
            ) : null}
        </div>
    );
}
