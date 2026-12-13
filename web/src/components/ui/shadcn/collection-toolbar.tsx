import { RotateCcw } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { ShadcnButton } from "./button";

/** 内容库与工作台的纯 shadcn 筛选工具栏，不依赖 AntD ConfigProvider。 */
export function ShadcnCollectionToolbar({ children, trailing, active, onReset, label }: { children: ReactNode; trailing?: ReactNode; active?: boolean; onReset?: () => void; label?: string }) {
    const { t } = useTranslation();
    const [inputModality, setInputModality] = useState<"keyboard" | "pointer">("keyboard");

    return (
        <section
            className="collection-toolbar"
            aria-label={label ?? t("account.layout.list.searchAndFilter")}
            data-input-modality={inputModality}
            onPointerDownCapture={() => setInputModality("pointer")}
            onKeyDownCapture={(event) => {
                if (!event.altKey && !event.ctrlKey && !event.metaKey) setInputModality("keyboard");
            }}
            onBlurCapture={(event) => {
                if (!event.currentTarget.contains(event.relatedTarget)) setInputModality("keyboard");
            }}
        >
            <div className="collection-toolbar-controls">{children}</div>
            <div className="collection-toolbar-actions">
                {active && onReset ? (
                    <ShadcnButton variant="ghost" size="sm" onClick={onReset}>
                        <RotateCcw className="size-3.5" />
                        <span>{t("account.layout.list.reset")}</span>
                    </ShadcnButton>
                ) : null}
                {trailing}
            </div>
        </section>
    );
}
