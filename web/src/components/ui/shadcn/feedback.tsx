import * as React from "react";
import { AlertCircle, CheckCircle2, Info, Loader2, TriangleAlert, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { ShadcnButton } from "./button";
import { ShadcnDialog, ShadcnDialogContent, ShadcnDialogDescription, ShadcnDialogTitle } from "./dialog";

export type ShadcnToastTone = "success" | "error" | "warning" | "info" | "loading";

type ToastEntry = {
    id: number;
    key?: string;
    tone: ShadcnToastTone;
    text: string;
};

export type ShadcnNotificationOptions = {
    key?: string;
    tone?: Exclude<ShadcnToastTone, "loading">;
    title: React.ReactNode;
    description?: React.ReactNode;
    action?: React.ReactNode;
    duration?: number;
};

type NotificationEntry = ShadcnNotificationOptions & {
    id: number;
};

export type ShadcnConfirmOptions = {
    title: React.ReactNode;
    content?: React.ReactNode;
    okText?: string;
    cancelText?: string;
    danger?: boolean;
    onOk?: () => void | Promise<void>;
};

export type ShadcnToastInput = string | { content: React.ReactNode; key?: string; duration?: number };

export type ShadcnFeedbackAPI = {
    message: {
        success: (input: ShadcnToastInput) => void;
        error: (input: ShadcnToastInput) => void;
        warning: (input: ShadcnToastInput) => void;
        info: (input: ShadcnToastInput) => void;
        loading: (input: ShadcnToastInput) => () => void;
        destroy: (key?: string) => void;
    };
    notification: {
        open: (options: ShadcnNotificationOptions) => void;
        success: (options: Omit<ShadcnNotificationOptions, "tone">) => void;
        error: (options: Omit<ShadcnNotificationOptions, "tone">) => void;
        warning: (options: Omit<ShadcnNotificationOptions, "tone">) => void;
        info: (options: Omit<ShadcnNotificationOptions, "tone">) => void;
        destroy: (key?: string) => void;
    };
    confirm: (options: ShadcnConfirmOptions) => void;
};

const FeedbackContext = React.createContext<ShadcnFeedbackAPI | null>(null);

let toastSeq = 1;
let notificationSeq = 1;
const recentToastAt = new Map<string, number>();

function normalizeToastInput(input: ShadcnToastInput): { text: string; key?: string; duration?: number } {
    if (typeof input === "string") return { text: input };
    return { text: String(input.content ?? ""), key: input.key, duration: input.duration };
}

export function ShadcnFeedbackProvider({ children }: { children: React.ReactNode }) {
    const [toasts, setToasts] = React.useState<ToastEntry[]>([]);
    const [notifications, setNotifications] = React.useState<NotificationEntry[]>([]);
    const [confirmState, setConfirmState] = React.useState<ShadcnConfirmOptions | null>(null);
    const [confirmBusy, setConfirmBusy] = React.useState(false);

    const dismissToast = React.useCallback((targetKeyOrId?: string | number) => {
        if (targetKeyOrId === undefined) {
            setToasts([]);
            return;
        }
        setToasts((current) => current.filter((item) => item.id !== targetKeyOrId && item.key !== targetKeyOrId));
    }, []);

    const pushToast = React.useCallback((tone: ShadcnToastTone, input: ShadcnToastInput) => {
        const { text, key, duration } = normalizeToastInput(input);
        const clean = text.trim();
        if (!clean) return () => {};
        if (tone !== "loading" && !key) {
            const dedupeKey = `${tone}:${clean}`;
            const now = Date.now();
            if (now - (recentToastAt.get(dedupeKey) || 0) < 1200) return () => {};
            recentToastAt.set(dedupeKey, now);
        }
        const id = toastSeq++;
        setToasts((current) => {
            const filtered = key ? current.filter((item) => item.key !== key) : current;
            return [...filtered.slice(-2), { id, key, tone, text: clean }];
        });
        const timeoutMs = duration !== undefined ? duration * 1000 : tone === "loading" ? 0 : 3200;
        if (timeoutMs > 0 && typeof window !== "undefined") {
            window.setTimeout(() => {
                setToasts((current) => current.filter((item) => item.id !== id));
            }, timeoutMs);
        }
        return () => {
            setToasts((current) => current.filter((item) => item.id !== id && (!key || item.key !== key)));
        };
    }, []);

    const dismissNotification = React.useCallback((targetKeyOrId?: string | number) => {
        if (targetKeyOrId === undefined) {
            setNotifications([]);
            return;
        }
        setNotifications((current) => current.filter((item) => item.id !== targetKeyOrId && item.key !== targetKeyOrId));
    }, []);

    const pushNotification = React.useCallback((options: ShadcnNotificationOptions) => {
        const id = notificationSeq++;
        const entry: NotificationEntry = { ...options, id };
        setNotifications((current) => {
            const filtered = options.key ? current.filter((item) => item.key !== options.key) : current;
            return [...filtered.slice(-2), entry];
        });
        const durationSec = options.duration ?? 4.5;
        if (durationSec > 0 && typeof window !== "undefined") {
            window.setTimeout(() => {
                setNotifications((current) => current.filter((item) => item.id !== id));
            }, durationSec * 1000);
        }
    }, []);

    const api = React.useMemo<ShadcnFeedbackAPI>(
        () => ({
            message: {
                success: (input) => void pushToast("success", input),
                error: (input) => void pushToast("error", input),
                warning: (input) => void pushToast("warning", input),
                info: (input) => void pushToast("info", input),
                loading: (input) => pushToast("loading", input),
                destroy: (key) => dismissToast(key),
            },
            notification: {
                open: (options) => pushNotification(options),
                success: (options) => pushNotification({ ...options, tone: "success" }),
                error: (options) => pushNotification({ ...options, tone: "error" }),
                warning: (options) => pushNotification({ ...options, tone: "warning" }),
                info: (options) => pushNotification({ ...options, tone: "info" }),
                destroy: (key) => dismissNotification(key),
            },
            confirm: (options) => {
                setConfirmBusy(false);
                setConfirmState(options);
            },
        }),
        [dismissNotification, dismissToast, pushNotification, pushToast],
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
            case "loading":
                return <Loader2 className="size-4 shrink-0 animate-spin text-[var(--user-ink)]" aria-hidden="true" />;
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
            {notifications.length > 0 ? (
                <div className="pointer-events-none fixed top-4 right-4 z-[1490] flex w-[min(92vw,380px)] flex-col gap-2.5" role="region" aria-label="系统通知">
                    {notifications.map((item) => (
                        <div
                            key={item.id}
                            className="pointer-events-auto flex items-start gap-3 rounded-2xl border border-[var(--jm-border-strong)] bg-[var(--jm-popover-bg)] p-4 text-sm text-[var(--user-ink)] shadow-[0_24px_60px_-18px_rgba(0,0,0,0.75)] backdrop-blur-2xl"
                        >
                            <div className="mt-0.5">{toneIcon(item.tone ?? "info")}</div>
                            <div className="min-w-0 flex-1 space-y-1">
                                <div className="font-semibold leading-snug text-[var(--user-ink)]">{item.title}</div>
                                {item.description ? <div className="text-xs leading-relaxed text-[var(--user-ink-muted)]">{item.description}</div> : null}
                                {item.action ? <div className="pt-1.5">{item.action}</div> : null}
                            </div>
                            <button
                                type="button"
                                aria-label="关闭通知"
                                onClick={() => dismissNotification(item.id)}
                                className="grid size-6 shrink-0 place-items-center rounded-lg text-[var(--user-ink-soft)] hover:bg-[var(--jm-surface-hover)] hover:text-[var(--user-ink)] cursor-pointer"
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
        loading: () => () => {},
        destroy: () => {},
    },
    notification: {
        open: () => {},
        success: () => {},
        error: () => {},
        warning: () => {},
        info: () => {},
        destroy: () => {},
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
