import type { ReactNode } from "react";
import { Suspense, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { ConfigProvider } from "antd";
import type { Locale as AntdLocale } from "antd/es/locale";
import zhCN from "antd/locale/zh_CN";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";
import { I18nextProvider, useTranslation } from "react-i18next";

import { AuthSessionHydrator } from "@/components/auth/auth-session-hydrator";
import { AppFeedbackProvider } from "@/components/layout/app-feedback";
import { FullScreenLoader } from "@/components/ui/aceternity/full-screen-loader";
import { getAntThemeConfig } from "@/lib/app-theme";
import { applySkinTheme } from "@/lib/skin-themes";
import { appQueryClient } from "@/lib/query-client";
import { isIsolatedPrevisRepro } from "@/lib/dev-repro";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import { useActiveTheme } from "@/stores/canvas/use-canvas-theme-store";
import { applyAppearanceMetadata, useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";
import { refreshGlobalConfigBootstrap } from "@/stores/use-global-config-store";
import { i18n } from "@/i18n";
import type { AppLocale } from "@/i18n/locales";
import { useLocaleStore } from "@/stores/use-locale-store";
import { useEffectiveSkin } from "@/stores/use-appearance-preferences-store";
import { applyThemePackCanvas } from "@/themes/apply";
import { ensureThemePackLoaded } from "@/themes/load";

const DAYJS_LOCALES: Record<AppLocale, string> = { "zh-CN": "zh-cn", "en-US": "en", "fr-FR": "fr", "de-DE": "de", "ja-JP": "ja", "ko-KR": "ko" };

async function loadAntdAndDayjsLocale(locale: AppLocale): Promise<AntdLocale> {
    switch (locale) {
        case "en-US":
            return (await import("antd/locale/en_US")).default;
        case "fr-FR":
            await import("dayjs/locale/fr");
            return (await import("antd/locale/fr_FR")).default;
        case "de-DE":
            await import("dayjs/locale/de");
            return (await import("antd/locale/de_DE")).default;
        case "ja-JP":
            await import("dayjs/locale/ja");
            return (await import("antd/locale/ja_JP")).default;
        case "ko-KR":
            await import("dayjs/locale/ko");
            return (await import("antd/locale/ko_KR")).default;
        default:
            return zhCN;
    }
}

const ClientRootInit = preloadableLazy<{ children: ReactNode }>(() => import("@/components/layout/client-root-init").then((module) => ({ default: module.ClientRootInit })));

function ClientRootBoundary({ children }: { children: ReactNode }) {
    const authenticated = useUserStore((state) => Boolean(state.user));
    const { t } = useTranslation();
    if (!authenticated) return children;
    return (
        <Suspense fallback={<FullScreenLoader label={t("shell.preparing")} detail={t("shell.preparingDetail")} />}>
            <ClientRootInit>{children}</ClientRootInit>
        </Suspense>
    );
}

export function AppProviders({ children }: { children: ReactNode }) {
    const theme = useActiveTheme();
    const dark = theme === "dark";
    const appearance = useAppearanceStore((state) => state.appearance);
    const skin = useEffectiveSkin();
    const locale = useLocaleStore((state) => state.locale);
    const [antdLocale, setAntdLocale] = useState<AntdLocale>(zhCN);
    const [themePackVersion, setThemePackVersion] = useState(0);

    const antThemeConfig = useMemo(() => getAntThemeConfig(dark, skin), [dark, skin]);

    useEffect(() => {
        const root = document.documentElement;
        const pointer = () => root.toggleAttribute("data-pointer-focus", true);
        const keyboard = () => root.removeAttribute("data-pointer-focus");
        document.addEventListener("pointerdown", pointer, { capture: true, passive: true });
        document.addEventListener("keydown", keyboard, true);
        return () => {
            document.removeEventListener("pointerdown", pointer, true);
            document.removeEventListener("keydown", keyboard, true);
            root.removeAttribute("data-pointer-focus");
        };
    }, []);

    useEffect(() => {
        let cancelled = false;
        document.documentElement.lang = locale;
        if (locale === "zh-CN") {
            dayjs.locale("zh-cn");
            setAntdLocale(zhCN);
            return;
        }
        void loadAntdAndDayjsLocale(locale).then((loaded) => {
            if (cancelled) return;
            dayjs.locale(DAYJS_LOCALES[locale]);
            setAntdLocale(loaded);
        });
        return () => {
            cancelled = true;
        };
    }, [locale]);

    useEffect(() => {
        let cancelled = false;
        void ensureThemePackLoaded(skin.id).then((loaded) => {
            if (!cancelled && loaded) setThemePackVersion((v) => v + 1);
        });
        return () => {
            cancelled = true;
        };
    }, [skin.id]);

    useLayoutEffect(() => {
        document.documentElement.classList.toggle("dark", dark);
        document.documentElement.style.colorScheme = theme;
        applyThemePackCanvas(skin.id);
        applySkinTheme(skin, theme);
        applyAppearanceMetadata({ ...appearance, activeSkin: skin });
    }, [appearance, dark, theme, skin, themePackVersion]);

    const isolateDevRepro = typeof window !== "undefined" && isIsolatedPrevisRepro(import.meta.env.DEV, window.location.pathname);

    useEffect(() => {
        if (isolateDevRepro) return;
        // 通过全站唯一聚合接口拉取配置（支持 ETag 304 协商缓存），一次同步品牌、功能开关、限额与默认规格。
        void refreshGlobalConfigBootstrap();
        const refresh = () => {
            if (document.visibilityState === "visible") void refreshGlobalConfigBootstrap();
        };
        window.addEventListener("focus", refresh);
        document.addEventListener("visibilitychange", refresh);
        return () => {
            window.removeEventListener("focus", refresh);
            document.removeEventListener("visibilitychange", refresh);
        };
    }, [isolateDevRepro]);

    return (
        <I18nextProvider i18n={i18n}>
            <ConfigProvider locale={antdLocale} theme={antThemeConfig} wave={{ disabled: true }} button={{ autoInsertSpace: false }}>
                <AppFeedbackProvider>
                    <QueryClientProvider client={appQueryClient}>
                        {isolateDevRepro ? (
                            children
                        ) : (
                            <AuthSessionHydrator>
                                <ClientRootBoundary>{children}</ClientRootBoundary>
                            </AuthSessionHydrator>
                        )}
                    </QueryClientProvider>
                </AppFeedbackProvider>
            </ConfigProvider>
        </I18nextProvider>
    );
}
