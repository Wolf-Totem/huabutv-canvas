import * as React from "react";
import { Eye, EyeOff } from "lucide-react";
import { cn } from "@/lib/utils";

export const ShadcnInput = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(({ className, type = "text", ...props }, ref) => (
    <input
        ref={ref}
        type={type}
        className={cn(
            "flex h-10 w-full rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-3.5 text-sm text-[var(--user-ink)] placeholder:text-[var(--user-ink-soft)] transition-colors focus-visible:border-[var(--jm-accent)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jm-accent-soft)] disabled:cursor-not-allowed disabled:opacity-50",
            className,
        )}
        {...props}
    />
));
ShadcnInput.displayName = "ShadcnInput";

export const ShadcnPasswordInput = React.forwardRef<HTMLInputElement, Omit<React.InputHTMLAttributes<HTMLInputElement>, "type">>(({ className, ...props }, ref) => {
    const [visible, setVisible] = React.useState(false);
    return (
        <div className="relative flex w-full items-center">
            <ShadcnInput ref={ref} type={visible ? "text" : "password"} className={cn("pr-10", className)} {...props} />
            <button
                type="button"
                tabIndex={-1}
                aria-label={visible ? "隐藏密码" : "显示密码"}
                onClick={() => setVisible((prev) => !prev)}
                className="absolute right-2.5 grid size-7 place-items-center rounded-lg text-[var(--user-ink-soft)] transition-colors hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
            >
                {visible ? <EyeOff className="size-4" aria-hidden="true" /> : <Eye className="size-4" aria-hidden="true" />}
            </button>
        </div>
    );
});
ShadcnPasswordInput.displayName = "ShadcnPasswordInput";

export const ShadcnTextarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(({ className, ...props }, ref) => (
    <textarea
        ref={ref}
        className={cn(
            "flex min-h-[84px] w-full rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-3.5 py-2.5 text-sm text-[var(--user-ink)] placeholder:text-[var(--user-ink-soft)] transition-colors focus-visible:border-[var(--jm-accent)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jm-accent-soft)] disabled:cursor-not-allowed disabled:opacity-50",
            className,
        )}
        {...props}
    />
));
ShadcnTextarea.displayName = "ShadcnTextarea";

export const ShadcnLabel = React.forwardRef<HTMLLabelElement, React.LabelHTMLAttributes<HTMLLabelElement>>(({ className, ...props }, ref) => (
    <label ref={ref} className={cn("block text-xs font-medium text-[var(--user-ink-muted)]", className)} {...props} />
));
ShadcnLabel.displayName = "ShadcnLabel";
