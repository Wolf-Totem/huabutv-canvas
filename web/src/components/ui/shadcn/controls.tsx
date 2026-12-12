import * as React from "react";
import * as SwitchPrimitives from "@radix-ui/react-switch";
import { Check } from "lucide-react";
import { cn } from "@/lib/utils";

export const ShadcnSwitch = React.forwardRef<React.ComponentRef<typeof SwitchPrimitives.Root>, React.ComponentPropsWithoutRef<typeof SwitchPrimitives.Root>>(({ className, ...props }, ref) => (
    <SwitchPrimitives.Root
        ref={ref}
        className={cn(
            "peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-[var(--jm-border-strong)] bg-[var(--jm-surface-hover)] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jm-accent-soft)] disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:border-transparent data-[state=checked]:bg-[var(--jm-accent)]",
            className,
        )}
        {...props}
    >
        <SwitchPrimitives.Thumb className={cn("pointer-events-none block size-4 rounded-full bg-white shadow-sm ring-0 transition-transform data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0.5")} />
    </SwitchPrimitives.Root>
));
ShadcnSwitch.displayName = "ShadcnSwitch";

export interface ShadcnCheckboxProps extends Omit<React.InputHTMLAttributes<HTMLInputElement>, "type" | "onChange"> {
    checked?: boolean;
    onCheckedChange?: (checked: boolean) => void;
    children?: React.ReactNode;
}

export const ShadcnCheckbox = React.forwardRef<HTMLInputElement, ShadcnCheckboxProps>(({ className, checked = false, disabled, onCheckedChange, children, id, ...props }, ref) => (
    <label className={cn("inline-flex items-start gap-2.5 text-xs text-[var(--user-ink-muted)] select-none", disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer", className)}>
        <span className="relative mt-0.5 inline-flex size-4 shrink-0 items-center justify-center">
            <input ref={ref} id={id} type="checkbox" checked={checked} disabled={disabled} onChange={(event) => onCheckedChange?.(event.target.checked)} className="peer sr-only" {...props} />
            <span
                aria-hidden="true"
                className={cn(
                    "grid size-4 place-items-center rounded-[5px] border transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-[var(--jm-accent-soft)]",
                    checked ? "border-transparent bg-[var(--jm-accent)] text-[#04111a]" : "border-[var(--jm-border-strong)] bg-[var(--jm-surface-elevated)] text-transparent",
                )}
            >
                <Check className="size-3" strokeWidth={2.75} />
            </span>
        </span>
        {children ? <span className="min-w-0 leading-relaxed">{children}</span> : null}
    </label>
));
ShadcnCheckbox.displayName = "ShadcnCheckbox";
