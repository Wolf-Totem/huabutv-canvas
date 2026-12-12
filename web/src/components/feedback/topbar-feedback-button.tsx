import { lazy, Suspense, useState } from "react";
import { MessageSquarePlus } from "lucide-react";
import { useTranslation } from "react-i18next";

import { useUserFeedbackEnabled } from "@/lib/plugins/builtin/user-feedback";

const FeedbackModal = lazy(() => import("./feedback-modal").then((module) => ({ default: module.FeedbackModal })));
const LegacyAntdScope = lazy(() => import("@/components/layout/legacy-antd-scope").then((module) => ({ default: module.LegacyAntdScope })));

export function TopbarFeedbackButton() {
    const { t } = useTranslation();
    const enabled = useUserFeedbackEnabled();
    const [open, setOpen] = useState(false);

    if (!enabled) return null;

    return (
        <>
            <button type="button" className="app-workspace-topbar-icon-button" aria-label={t("account.feedback.buttonLabel")} title={t("account.feedback.buttonTitle")} onClick={() => setOpen(true)}>
                <MessageSquarePlus aria-hidden="true" />
            </button>
            {open ? (
                <Suspense fallback={null}>
                    <LegacyAntdScope workspace>
                        <FeedbackModal open={open} onClose={() => setOpen(false)} />
                    </LegacyAntdScope>
                </Suspense>
            ) : null}
        </>
    );
}
