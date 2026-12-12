import type { ReactNode } from "react";
import { useEffect, useMemo, useState } from "react";
import { App, ConfigProvider } from "antd";
import type { AppProps } from "antd";
import type { Locale as AntdLocale } from "antd/es/locale";
import zhCN from "antd/locale/zh_CN";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";

import { getAntThemeConfig, getWorkspaceAntThemeConfig } from "@/lib/app-theme";
import { installMessageDedupe } from "@/lib/message-dedupe";
import { useActiveTheme } from "@/stores/canvas/use-canvas-theme-store";
import { useEffectiveSkin } from "@/stores/use-appearance-preferences-store";
import { useLocaleStore } from "@/stores/use-locale-store";
import type { AppLocale } from "@/i18n/locales";

const DAYJS_LOCALES: Record<AppLocale, string> = { "zh-CN": "zh-cn", "en-US": "en", "fr-FR": "fr", "de-DE": "de", "ja-JP": "ja", "ko-KR": "ko" };

export const LEGACY_APP_MESSAGE_CONFIG: AppProps["message"] = { duration: 3, maxCount: 3, top: 16 };
export const LEGACY_APP_NOTIFICATION_CONFIG: AppProps["notification"] = { duration: 4.5, maxCount: 3, placement: "topRight" };

const workspaceTheme = getWorkspaceAntThemeConfig();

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

function LegacyMessageDedupe({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    installMessageDedupe(message);
    return children;
}

/**
 * 仅包裹尚未迁移的旧 AntD 路由（如管理后台、短剧、旧设置页等），
 * 让已迁移为纯 shadcn/ui 的前台主路由（首页创作、顶栏、登录、MCP、画布列表等）零加载 AntD。
 */
export function LegacyAntdScope({ children, workspace = false }: { children: ReactNode; workspace?: boolean }) {
    const theme = useActiveTheme();
    const dark = theme === "dark";
    const skin = useEffectiveSkin();
    const locale = useLocaleStore((state) => state.locale);
    const [antdLocale, setAntdLocale] = useState<AntdLocale>(zhCN);

    const antThemeConfig = useMemo(() => getAntThemeConfig(dark, skin), [dark, skin]);

    useEffect(() => {
        let cancelled = false;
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

    const content = (
        <App message={LEGACY_APP_MESSAGE_CONFIG} notification={LEGACY_APP_NOTIFICATION_CONFIG}>
            <LegacyMessageDedupe>{children}</LegacyMessageDedupe>
        </App>
    );

    return (
        <ConfigProvider locale={antdLocale} theme={antThemeConfig} wave={{ disabled: true }} button={{ autoInsertSpace: false }}>
            {workspace ? (
                <ConfigProvider theme={workspaceTheme} select={{ classNames: { popup: { root: "workspace-quiet-popup" } } }} dropdown={{ classNames: { root: "workspace-quiet-popup" } }} popover={{ classNames: { root: "workspace-quiet-popup" } }}>
                    {content}
                </ConfigProvider>
            ) : (
                content
            )}
        </ConfigProvider>
    );
}

export default LegacyAntdScope;
