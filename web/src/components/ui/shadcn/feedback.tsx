import * as React from "react";
import { AlertCircle, CheckCircle2, Info, TriangleAlert, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { ShadcnButton } from "./button";
import { ShadcnDialog, ShadcnDialogContent, ShadcnDialogDescription, ShadcnDialogTitle } from "./dialog";

export type ShadcnToastTone = "success" | "error" | "warning" | "info";

type ToastEntry = {
    id: number;
    tone: ShadcnToastTone;
    text: string;
};

export type ShadcnConfirmOptions = {
    title: React.ReactNode;
    content?: React.ReactNode;
    okText?: string;
    cancelText?: string;
    danger?: boolean;
    onOk?: () => void | Promise<void>;
};

export type ShadcnFeedbackAPI = {
    message: {
        success: (text: string) => void;
        error: (text: string) => void;
        warning: (text: string) => void;
        info: (text: string) => void;
    };
    confirm: (options: ShadcnConfirmOptions) => void;
};

const FeedbackContext = React.createContext<ShadcnFeedbackAPI | null>(null);

let toastSeq = 1;
const recentToastAt = new Map<string, number>();

export function ShadcnFeedbackProvider({ children }: { children: React.ReactNode }) {
    const [toasts, setToasts] = React.useState<ToastEntry[]>([]);
    const [confirmState, setConfirmState] = React.useState<ShadcnConfirmOptions | null>(null);
    const [confirmBusy, setConfirmBusy] = React.useState(false);

    const pushToast = React.useCallback((tone: ShadcnToastTone, text: string) => {
        const clean = String(text || "").trim();
        if (!clean) return;
        const dedupeKey = `${tone}:${clean}`;
        const now = Date.now();
        if (now - (recentToastAt.get(dedupeKey) || 0) < 1200) return;
        recentToastAt.set(dedupeKey, now);
        const id = toastSeq++;
        setToasts((current) => [...current.slice(-2), { id, tone, text: clean }]);
        window.setTimeout(() => {
            setToasts((current) => current.filter((item) => item.id !== id));
        }, 3200);
    }, []);

    const api = React.useMemo<ShadcnFeedbackAPI>(
        () => ({
            message: {
                success: (text) => pushToast("success", text),
                error: (text) => pushToast("error", text),
                warning: (text) => pushToast("warning", text),
                info: (text) => pushToast("info", text),
            },
            confirm: (options) => {
                setConfirmBusy(false);
                setConfirmState(options);
            },
        }),
        [pushToast],
    );

    const handleConfirmOk = async () => {
        if (!confirmState) return;
        if (!confirmState.onOk) {
            setConfirmState(null);
            return;
        }
        setConfirmBusy(true);
        try {
            await confirmState.onOk();
            setConfirmState(null);
        } finally {
            setConfirmBusy(false);
        }
    };

    const toneIcon = (tone: ShadcnToastTone) => {
        switch (tone) {
            case "success":
                return <CheckCircle2 className="size-4 shrink-0 text-emerald-400" aria-hidden="true" />;
            case "error":
                return <AlertCircle className="size-4 shrink-0 text-red-400" aria-hidden="true" />;
            case "warning":
                return <TriangleAlert className="size-4 shrink-0 text-amber-400" aria-hidden="true" />;
            default:
                return <Info className="size-4 shrink-0 text-cyan-400" aria-hidden="true" />;
        }
    };

    return (
        <FeedbackContext.Provider value={api}>
            {children}
            {toasts.length > 0 ? (
                <div className="pointer-events-none fixed top-4 left-1/2 z-[1500] flex -translate-x-1/2 flex-col items-center gap-2 px-4" role="status" aria-live="polite">
                    {toasts.map((item) => (
                        <div
                            key={item.id}
                            className="pointer-events-auto flex max-w-md items-center gap-2.5 rounded-2xl border border-[var(--jm-border-strong)] bg-[var(--jm-popover-bg)] px-4 py-2.5 text-sm text-[var(--user-ink)] shadow-[0_18px_40px_-14px_rgba(0,0,0,0.65)] backdrop-blur-2xl"
                        >
                            {toneIcon(item.tone)}
                            <span className="min-w-0 leading-snug">{item.text}</span>
                            <button
                                type="button"
                                aria-label="关闭提示"
                                onClick={() => setToasts((current) => current.filter((t) => t.id !== item.id))}
                                className="ml-1 grid size-5 shrink-0 place-items-center rounded-md text-[var(--user-ink-soft)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
                            >
                                <X className="size-3.5" />
                            </button>
                        </div>
                    ))}
                </div>
            ) : null}
            <ShadcnDialog
                open={Boolean(confirmState)}
                onOpenChange={(open) => {
                    if (!open && !confirmBusy) setConfirmState(null);
                }}
            >
                <ShadcnDialogContent className="max-w-md">
                    <ShadcnDialogTitle>{confirmState?.title}</ShadcnDialogTitle>
                    {confirmState?.content ? <ShadcnDialogDescription className="mt-2 leading-relaxed">{confirmState.content}</ShadcnDialogDescription> : null}
                    <div className="mt-5 flex items-center justify-end gap-2">
                        <ShadcnButton variant="outline" size="sm" disabled={confirmBusy} onClick={() => setConfirmState(null)}>
                            {confirmState?.cancelText || "取消"}
                        </ShadcnButton>
                        <ShadcnButton variant={confirmState?.danger ? "destructive" : "primary"} size="sm" loading={confirmBusy} onClick={() => void handleConfirmOk()}>
                            {confirmState?.okText || "确认"}
                        </ShadcnButton>
                    </div>
                </ShadcnDialogContent>
            </ShadcnDialog>
        </FeedbackContext.Provider>
    );
}

const fallbackApi: ShadcnFeedbackAPI = {
    message: {
        success: () => {},
        error: () => {},
        warning: () => {},
        info: () => {},
    },
    confirm: (opts) => {
        if (typeof window !== "undefined" && window.confirm(typeof opts.title === "string" ? opts.title : "确认执行此操作？")) {
            void opts.onOk?.();
        }
    },
};

export function useShadcnFeedback(): ShadcnFeedbackAPI {
    return React.useContext(FeedbackContext) ?? fallbackApi;
}

export function ShadcnSkeleton({ className }: { className?: string }) {
    return <div className={cn("animate-pulse rounded-xl bg-[var(--jm-surface-elevated)]", className)} aria-hidden="true" />;
}
