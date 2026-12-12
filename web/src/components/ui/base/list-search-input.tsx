import { AGENT_LIST_SEARCH_EVENT } from "@/lib/agent-page-controls";
import { Search, X } from "lucide-react";
import { useEffect, useRef, useState, type InputHTMLAttributes, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import "./list-search-input.css";

type ListSearchInputProps = Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "defaultValue" | "onChange" | "onCompositionStart" | "onCompositionEnd" | "prefix" | "size"> & {
    value?: string;
    onValueChange: (value: string) => void;
    allowClear?: boolean;
    prefix?: ReactNode;
    size?: "small" | "middle" | "large";
};

export function ListSearchInput({ value = "", onValueChange, onKeyDown, allowClear = true, prefix, className, size, style, ...props }: ListSearchInputProps) {
    const { t } = useTranslation();
    const [draft, setDraft] = useState(value);
    const composing = useRef(false);
    const lastCommit = useRef(value);
    const inputRef = useRef<HTMLInputElement>(null);
    useEffect(() => {
        const input = inputRef.current;
        if (!input || props.disabled || props.readOnly) return;
        const apply = (event: Event) => {
            const query = (event as CustomEvent<unknown>).detail;
            if (typeof query !== "string" || composing.current) return;
            event.preventDefault();
            lastCommit.current = query;
            setDraft(query);
            onValueChange(query);
        };
        input.addEventListener(AGENT_LIST_SEARCH_EVENT, apply);
        return () => input.removeEventListener(AGENT_LIST_SEARCH_EVENT, apply);
    }, [props.disabled, props.readOnly, onValueChange]);
    useEffect(() => {
        if (!composing.current) {
            lastCommit.current = value;
            setDraft(value);
        }
    }, [value]);

    const commit = (next: string) => {
        setDraft(next);
        if (composing.current || next === lastCommit.current) return;
        lastCommit.current = next;
        onValueChange(next);
    };

    const heightClass = size === "small" ? "h-8" : size === "large" ? "h-10" : "h-9";

    return (
        <div
            style={style}
            className={cn(
                "list-search-field relative inline-flex items-center rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-3 text-sm text-[var(--user-ink)] transition-colors focus-within:border-[var(--jm-accent)] focus-within:ring-2 focus-within:ring-[var(--jm-accent-soft)]",
                heightClass,
                className,
            )}
        >
            <span className="mr-2 inline-flex shrink-0 items-center text-[var(--user-ink-soft)]">{prefix ?? <Search className="size-4" aria-hidden />}</span>
            <input
                {...props}
                ref={inputRef}
                data-agent-list-search=""
                value={draft}
                className="min-w-0 flex-1 bg-transparent text-sm text-[var(--user-ink)] placeholder:text-[var(--user-ink-soft)] outline-none disabled:cursor-not-allowed disabled:opacity-50"
                onCompositionStart={() => {
                    composing.current = true;
                }}
                onCompositionEnd={(event) => {
                    composing.current = false;
                    commit(event.currentTarget.value);
                }}
                onChange={(event) => commit(event.target.value)}
                onKeyDown={(event) => {
                    onKeyDown?.(event);
                    if (event.defaultPrevented || event.key !== "Escape" || !draft || !allowClear || props.readOnly || composing.current || event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229) return;
                    event.preventDefault();
                    event.stopPropagation();
                    commit("");
                }}
            />
            {allowClear && draft && !props.disabled && !props.readOnly ? (
                <button
                    type="button"
                    title={t("account.layout.list.clearSearch")}
                    onClick={() => {
                        commit("");
                        inputRef.current?.focus();
                    }}
                    className="ml-1 inline-flex size-5 shrink-0 items-center justify-center rounded-md text-[var(--user-ink-soft)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                >
                    <X className="size-3.5" aria-hidden />
                    <span className="sr-only">{t("account.layout.list.clearSearch")}</span>
                </button>
            ) : null}
        </div>
    );
}
