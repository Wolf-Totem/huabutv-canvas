import type { ReactNode } from "react";
import { lazy, Suspense, useEffect, useLayoutEffect, useState } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { I18nextProvider, useTranslation } from "react-i18next";

import { AuthSessionHydrator } from "@/components/auth/auth-session-hydrator";
import { AppFeedbackProvider } from "@/components/layout/app-feedback";
import { FullScreenLoader } from "@/components/ui/aceternity/full-screen-loader";
import { applySkinTheme } from "@/lib/skin-themes";
import { appQueryClient } from "@/lib/query-client";
import { isIsolatedPrevisRepro } from "@/lib/dev-repro";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import { useActiveTheme } from "@/stores/canvas/use-canvas-theme-store";
import { applyAppearanceMetadata, useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";
import { refreshGlobalConfigBootstrap } from "@/stores/use-global-config-store";
import { i18n } from "@/i18n";
import { useLocaleStore } from "@/stores/use-locale-store";
import { useEffectiveSkin } from "@/stores/use-appearance-preferences-store";
import { applyThemePackCanvas } from "@/themes/apply";
import { ensureThemePackLoaded } from "@/themes/load";
import { useCanvasTransferStore } from "@/stores/canvas/use-canvas-transfer-store";

const CanvasTransferDialogs = lazy(() => import("@/components/canvas/canvas-transfer-dialogs"));
const LegacyAntdScope = lazy(() => import("@/components/layout/legacy-antd-scope"));

function CanvasTransferOverlay() {
    const open = useCanvasTransferStore((state) => !!state.exportChoice || !!state.importRequest);
    return open ? (
        <Suspense fallback={null}>
            <LegacyAntdScope workspace>
                <CanvasTransferDialogs />
            </LegacyAntdScope>
        </Suspense>
    ) : null;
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
    const [themePackVersion, setThemePackVersion] = useState(0);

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
        document.documentElement.lang = locale;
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
            <AppFeedbackProvider>
                <QueryClientProvider client={appQueryClient}>
                    {isolateDevRepro ? (
                        children
                    ) : (
                        <AuthSessionHydrator>
                            <ClientRootBoundary>
                                {children}
                                <CanvasTransferOverlay />
                            </ClientRootBoundary>
                        </AuthSessionHydrator>
                    )}
                </QueryClientProvider>
            </AppFeedbackProvider>
        </I18nextProvider>
    );
}
