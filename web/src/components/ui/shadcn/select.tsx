import * as React from "react";
import { Check, ChevronDown, Loader2, Search, X } from "lucide-react";

import { cn } from "@/lib/utils";
import { ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger } from "./popover";

export interface ShadcnSelectOption<V extends string | number = string> {
    value: V;
    label: React.ReactNode;
    searchText?: string;
    disabled?: boolean;
}

export interface ShadcnSelectProps<V extends string | number = string> {
    value?: V;
    options: readonly ShadcnSelectOption<V>[];
    onChange?: (value: V) => void;
    placeholder?: string;
    disabled?: boolean;
    loading?: boolean;
    searchable?: boolean;
    searchPlaceholder?: string;
    emptyText?: string;
    allowClear?: boolean;
    onClear?: () => void;
    size?: "sm" | "md";
    ariaLabel?: string;
    "aria-label"?: string;
    className?: string;
    contentClassName?: string;
}

function optionText<V extends string | number>(option: ShadcnSelectOption<V>): string {
    if (option.searchText) return option.searchText;
    if (typeof option.label === "string" || typeof option.label === "number") return String(option.label);
    return String(option.value);
}

export function ShadcnSelect<V extends string | number = string>({
    value,
    options,
    onChange,
    placeholder = "请选择",
    disabled = false,
    loading = false,
    searchable = false,
    searchPlaceholder = "搜索选项…",
    emptyText = "暂无匹配项",
    allowClear = false,
    onClear,
    size = "md",
    ariaLabel,
    "aria-label": ariaLabelProp,
    className,
    contentClassName,
}: ShadcnSelectProps<V>) {
    const [open, setOpen] = React.useState(false);
    const [query, setQuery] = React.useState("");
    const searchInputRef = React.useRef<HTMLInputElement>(null);

    const selected = React.useMemo(() => options.find((opt) => opt.value === value), [options, value]);

    const filteredOptions = React.useMemo(() => {
        const keyword = query.trim().toLowerCase();
        if (!searchable || !keyword) return options;
        return options.filter((opt) => optionText(opt).toLowerCase().includes(keyword));
    }, [options, query, searchable]);

    React.useEffect(() => {
        if (!open) {
            setQuery("");
            return;
        }
        if (searchable) {
            const frame = requestAnimationFrame(() => searchInputRef.current?.focus());
            return () => cancelAnimationFrame(frame);
        }
    }, [open, searchable]);

    const resolvedAriaLabel = ariaLabelProp ?? ariaLabel;
    const heightClass = size === "sm" ? "h-8 px-2.5 text-xs" : "h-9 px-3 text-sm";

    return (
        <ShadcnPopover
            open={open}
            onOpenChange={(next) => {
                if (!disabled) setOpen(next);
            }}
        >
            <ShadcnPopoverTrigger asChild>
                <button
                    type="button"
                    role="combobox"
                    aria-expanded={open}
                    aria-label={resolvedAriaLabel}
                    disabled={disabled}
                    className={cn(
                        "inline-flex w-full items-center justify-between gap-2 rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-left text-[var(--user-ink)] transition-colors outline-none",
                        "hover:border-[var(--jm-border-strong)] focus-visible:border-[var(--jm-accent)] focus-visible:ring-2 focus-visible:ring-[var(--jm-accent-soft)]",
                        "disabled:cursor-not-allowed disabled:opacity-50",
                        heightClass,
                        className,
                    )}
                >
                    <span className={cn("min-w-0 flex-1 truncate", !selected && "text-[var(--user-ink-soft)]")}>{selected ? selected.label : placeholder}</span>
                    <span className="flex shrink-0 items-center gap-1 text-[var(--user-ink-soft)]">
                        {allowClear && selected && !disabled && onClear ? (
                            <span
                                role="button"
                                tabIndex={-1}
                                aria-label="清除选择"
                                className="grid size-4 place-items-center rounded-full hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)]"
                                onClick={(event) => {
                                    event.preventDefault();
                                    event.stopPropagation();
                                    onClear();
                                    setOpen(false);
                                }}
                            >
                                <X className="size-3" />
                            </span>
                        ) : null}
                        {loading ? <Loader2 className="size-3.5 animate-spin" aria-hidden="true" /> : <ChevronDown className={cn("size-3.5 transition-transform", open && "rotate-180")} aria-hidden="true" />}
                    </span>
                </button>
            </ShadcnPopoverTrigger>
            <ShadcnPopoverContent align="start" sideOffset={6} className={cn("w-[var(--radix-popover-trigger-width)] min-w-[180px] p-1.5", contentClassName)}>
                {searchable ? (
                    <div className="mb-1.5 flex items-center gap-1.5 rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-1.5">
                        <Search className="size-3.5 shrink-0 text-[var(--user-ink-soft)]" aria-hidden="true" />
                        <input
                            ref={searchInputRef}
                            type="text"
                            value={query}
                            onChange={(event) => setQuery(event.target.value)}
                            placeholder={searchPlaceholder}
                            className="w-full bg-transparent text-xs text-[var(--user-ink)] placeholder:text-[var(--user-ink-soft)] outline-none"
                        />
                    </div>
                ) : null}
                <div role="listbox" className="thin-scrollbar max-h-60 overflow-y-auto space-y-0.5">
                    {filteredOptions.length === 0 ? (
                        <div className="px-2.5 py-4 text-center text-xs text-[var(--user-ink-soft)]">{loading ? "正在加载…" : emptyText}</div>
                    ) : (
                        filteredOptions.map((option) => {
                            const isSelected = option.value === value;
                            return (
                                <button
                                    key={String(option.value)}
                                    type="button"
                                    role="option"
                                    aria-selected={isSelected}
                                    disabled={option.disabled}
                                    onClick={() => {
                                        if (option.disabled) return;
                                        onChange?.(option.value);
                                        setOpen(false);
                                    }}
                                    className={cn(
                                        "flex w-full items-center justify-between gap-2 rounded-xl px-2.5 py-1.5 text-left text-xs transition-colors outline-none cursor-pointer",
                                        "hover:bg-[var(--jm-surface-hover)] focus-visible:bg-[var(--jm-surface-hover)]",
                                        "disabled:cursor-not-allowed disabled:opacity-45",
                                        isSelected ? "bg-[var(--jm-accent-soft)] font-medium text-[var(--jm-accent)]" : "text-[var(--user-ink)]",
                                    )}
                                >
                                    <span className="min-w-0 flex-1 truncate">{option.label}</span>
                                    {isSelected ? <Check className="size-3.5 shrink-0" aria-hidden="true" /> : null}
                                </button>
                            );
                        })
                    )}
                </div>
            </ShadcnPopoverContent>
        </ShadcnPopover>
    );
}

export interface ShadcnTagInputProps {
    value: string[];
    onChange?: (next: string[]) => void;
    placeholder?: string;
    disabled?: boolean;
    separators?: readonly string[];
    ariaLabel?: string;
    "aria-label"?: string;
    className?: string;
}

export function ShadcnTagInput({ value, onChange, placeholder = "输入标签后按回车添加", disabled = false, separators = [",", "，"], ariaLabel, "aria-label": ariaLabelProp, className }: ShadcnTagInputProps) {
    const [draft, setDraft] = React.useState("");

    const commitTokens = React.useCallback(
        (raw: string) => {
            const pattern = new RegExp(`[${separators.map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("")}\\n]+`);
            const parts = raw
                .split(pattern)
                .map((part) => part.trim())
                .filter(Boolean);
            if (!parts.length) return;
            const next = [...value];
            let changed = false;
            for (const token of parts) {
                if (!next.includes(token)) {
                    next.push(token);
                    changed = true;
                }
            }
            if (changed) onChange?.(next);
        },
        [onChange, separators, value],
    );

    return (
        <div
            className={cn(
                "flex min-h-9 w-full flex-wrap items-center gap-1.5 rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-1.5 text-xs transition-colors",
                "focus-within:border-[var(--jm-accent)] focus-within:ring-2 focus-within:ring-[var(--jm-accent-soft)]",
                disabled && "cursor-not-allowed opacity-50",
                className,
            )}
        >
            {value.map((tag) => (
                <span key={tag} className="inline-flex max-w-full items-center gap-1 rounded-lg bg-[var(--jm-surface-hover)] px-2 py-0.5 text-xs text-[var(--user-ink)]">
                    <span className="truncate">{tag}</span>
                    {!disabled ? (
                        <button type="button" aria-label={`移除标签 ${tag}`} onClick={() => onChange?.(value.filter((item) => item !== tag))} className="text-[var(--user-ink-soft)] hover:text-[var(--user-ink)] cursor-pointer">
                            <X className="size-3" />
                        </button>
                    ) : null}
                </span>
            ))}
            <input
                type="text"
                value={draft}
                disabled={disabled}
                aria-label={ariaLabelProp ?? ariaLabel}
                placeholder={value.length === 0 ? placeholder : ""}
                onChange={(event) => {
                    const nextRaw = event.target.value;
                    if (separators.some((sep) => nextRaw.includes(sep))) {
                        commitTokens(nextRaw);
                        setDraft("");
                    } else {
                        setDraft(nextRaw);
                    }
                }}
                onKeyDown={(event) => {
                    if (event.key === "Enter" && !event.nativeEvent.isComposing) {
                        if (draft.trim()) {
                            event.preventDefault();
                            commitTokens(draft);
                            setDraft("");
                        }
                    } else if (event.key === "Backspace" && !draft && value.length > 0) {
                        onChange?.(value.slice(0, -1));
                    }
                }}
                onBlur={() => {
                    if (draft.trim()) {
                        commitTokens(draft);
                        setDraft("");
                    }
                }}
                className="min-w-[80px] flex-1 bg-transparent text-xs text-[var(--user-ink)] placeholder:text-[var(--user-ink-soft)] outline-none"
            />
        </div>
    );
}
