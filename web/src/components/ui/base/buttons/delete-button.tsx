import { Check, Trash2, X } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { ShadcnButton, ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger } from "@/components/ui/shadcn";

/** 原位确认只在真实请求完成后关闭；失败保留操作上下文。 */
export function DeleteButton({ label, description, onConfirm }: { label: string; description: string; onConfirm: () => Promise<unknown> }) {
    const { t } = useTranslation();
    const [open, setOpen] = useState(false);
    const [pending, setPending] = useState(false);
    const [error, setError] = useState("");
    const busy = useRef(false);
    const trigger = useRef<HTMLButtonElement>(null);
    const close = () => {
        if (!busy.current) {
            setOpen(false);
            trigger.current?.focus();
        }
    };
    const confirm = async () => {
        if (busy.current) return;
        busy.current = true;
        setPending(true);
        setError("");
        try {
            await onConfirm();
            setOpen(false);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : t("account.ui.delete.failed"));
        } finally {
            busy.current = false;
            setPending(false);
        }
    };
    return (
        <span
            className="product-delete"
            onClick={(event) => {
                event.preventDefault();
                event.stopPropagation();
            }}
            onKeyDown={(event) => {
                if (event.key === "Escape") {
                    event.stopPropagation();
                    close();
                }
            }}
        >
            <ShadcnPopover
                open={open}
                onOpenChange={(next) => {
                    if (!busy.current) {
                        setOpen(next);
                        setError("");
                    }
                }}
            >
                <ShadcnPopoverTrigger asChild>
                    <button ref={trigger} type="button" className="product-icon-button product-delete-trigger" aria-label={label} aria-expanded={open} aria-haspopup="dialog">
                        <Trash2 />
                    </button>
                </ShadcnPopoverTrigger>
                <ShadcnPopoverContent align="end" side="bottom" className="w-72 p-3.5">
                    <div className="product-delete-confirm" role="dialog" aria-label={label} aria-busy={pending}>
                        <strong>{t("account.ui.delete.question", { label })}</strong>
                        <p>{description}</p>
                        {error ? (
                            <p role="alert" className="product-delete-error">
                                {error}
                            </p>
                        ) : null}
                        <div className="product-delete-confirm-actions">
                            <ShadcnButton variant="outline" size="sm" autoFocus disabled={pending} onClick={close}>
                                <X className="size-3.5" />
                                <span>{t("common.cancel")}</span>
                            </ShadcnButton>
                            <ShadcnButton variant="destructive" size="sm" loading={pending} onClick={() => void confirm()}>
                                <Check className="size-3.5" />
                                <span>{t("account.ui.delete.confirm")}</span>
                            </ShadcnButton>
                        </div>
                    </div>
                </ShadcnPopoverContent>
            </ShadcnPopover>
        </span>
    );
}
