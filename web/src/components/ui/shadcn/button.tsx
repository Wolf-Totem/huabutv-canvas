import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
    "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-xl text-sm font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jm-ring)] disabled:pointer-events-none disabled:opacity-45 cursor-pointer select-none",
    {
        variants: {
            variant: {
                primary: "bg-[var(--jm-btn-primary-bg)] text-[var(--jm-btn-primary-fg)] font-semibold hover:bg-[var(--jm-btn-primary-hover)] active:scale-[0.98]",
                default: "bg-[var(--jm-surface-elevated)] text-[var(--user-ink)] border border-[var(--jm-border)] hover:bg-[var(--jm-surface-hover)] hover:border-[var(--jm-border-strong)]",
                glass: "bg-white/10 text-white border border-white/16 backdrop-blur-md hover:bg-white/16 hover:border-white/24",
                outline: "border border-[var(--jm-border)] bg-transparent text-[var(--user-ink)] hover:bg-[var(--jm-surface-hover)]",
                ghost: "bg-transparent text-[var(--user-ink-muted)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)]",
                destructive: "bg-red-600 text-white hover:bg-red-500",
            },
            size: {
                xs: "h-7 rounded-lg px-2.5 text-xs",
                sm: "h-8 rounded-lg px-3 text-xs",
                md: "h-9 rounded-xl px-4 text-sm",
                lg: "h-11 rounded-2xl px-5 text-sm",
                pill: "h-9 rounded-full px-4 text-xs",
                icon: "size-9 rounded-xl p-0",
            },
        },
        defaultVariants: {
            variant: "default",
            size: "md",
        },
    },
);

export interface ShadcnButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {
    asChild?: boolean;
    loading?: boolean;
}

export const ShadcnButton = React.forwardRef<HTMLButtonElement, ShadcnButtonProps>(({ className, variant, size, asChild = false, loading = false, disabled, children, type = "button", ...props }, ref) => {
    const Comp = asChild ? Slot : "button";
    if (asChild) {
        return (
            <Comp ref={ref} className={cn(buttonVariants({ variant, size, className }))} {...props}>
                {children}
            </Comp>
        );
    }
    return (
        <Comp ref={ref} type={type} disabled={disabled || loading} className={cn(buttonVariants({ variant, size, className }))} {...props}>
            {loading ? <Loader2 className="size-4 shrink-0 animate-spin" aria-hidden="true" /> : null}
            {children}
        </Comp>
    );
});
ShadcnButton.displayName = "ShadcnButton";

export { buttonVariants };
