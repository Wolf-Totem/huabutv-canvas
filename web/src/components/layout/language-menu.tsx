import { Check, ChevronDown, Languages } from "lucide-react";
import { useTranslation } from "react-i18next";

import { ShadcnDropdownMenu, ShadcnDropdownMenuContent, ShadcnDropdownMenuItem, ShadcnDropdownMenuTrigger } from "@/components/ui/shadcn";

import { switchLocale } from "@/i18n";
import { SUPPORTED_LOCALES, type AppLocale } from "@/i18n/locales";
import { cn } from "@/lib/utils";
import { useLocaleStore } from "@/stores/use-locale-store";

import "./language-menu.css";

/**
 * 界面语言入口。顶栏用图标，登录页显示当前语言。
 * 选项显示各语言自称 + 英文名，切换后整页刷新（见 switchLocale）。
 */
export function LanguageMenu({ variant = "topbar", className }: { variant?: "topbar" | "auth"; className?: string }) {
    const { t } = useTranslation();
    const locale = useLocaleStore((state) => state.locale);
    const current = SUPPORTED_LOCALES.find((item) => item.code === locale) ?? SUPPORTED_LOCALES[0];
    return (
        <ShadcnDropdownMenu>
            <ShadcnDropdownMenuTrigger asChild>
                <button
                    type="button"
                    className={cn(variant === "topbar" ? "app-workspace-topbar-icon-button" : "auth-scene-return language-menu-auth-trigger", "language-menu-trigger", className)}
                    aria-label={t("language.selectLabel")}
                    title={t("language.selectLabel")}
                >
                    <Languages aria-hidden />
                    {variant === "auth" ? (
                        <>
                            <span>{current.short}</span>
                            <ChevronDown aria-hidden className="language-menu-chevron" />
                        </>
                    ) : null}
                </button>
            </ShadcnDropdownMenuTrigger>
            <ShadcnDropdownMenuContent align="end" className="language-menu-dropdown min-w-[196px]">
                {SUPPORTED_LOCALES.map((item) => (
                    <ShadcnDropdownMenuItem key={item.code} onSelect={() => switchLocale(item.code as AppLocale)} className={cn("justify-between py-2", item.code === locale && "bg-[var(--jm-surface-hover)]")}>
                        <span className="language-menu-option" lang={item.code}>
                            <span className="language-menu-option-copy">
                                <strong>{item.label}</strong>
                                <small>{item.english}</small>
                            </span>
                            {item.code === locale ? <Check aria-hidden className="language-menu-option-check" /> : null}
                        </span>
                    </ShadcnDropdownMenuItem>
                ))}
            </ShadcnDropdownMenuContent>
        </ShadcnDropdownMenu>
    );
}

/** 设置页使用的语言卡片组：一眼看到全部语言，当前语言用 aria-pressed 标出。 */
export function LanguageOptionGrid() {
    const locale = useLocaleStore((state) => state.locale);
    return (
        <div className="language-option-grid" role="group">
            {SUPPORTED_LOCALES.map((item) => (
                <button key={item.code} type="button" lang={item.code} className="language-option-card" aria-pressed={item.code === locale} onClick={() => switchLocale(item.code)}>
                    <span>
                        <strong>{item.label}</strong>
                        <small>{item.english}</small>
                    </span>
                    {item.code === locale ? <Check aria-hidden /> : null}
                </button>
            ))}
        </div>
    );
}
