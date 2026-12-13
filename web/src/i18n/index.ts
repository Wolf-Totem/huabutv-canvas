import i18next, { type Resource } from "i18next";
import { initReactI18next } from "react-i18next";

import { useLocaleStore } from "@/stores/use-locale-store";
import { DEFAULT_LOCALE, type AppLocale } from "./locales";
import { zhCN } from "./messages/zh-CN";
import { zhCN as createZhCN } from "./messages/areas/create/zh-CN";
import { zhCN as libraryZhCN } from "./messages/areas/library/zh-CN";
import { zhCN as accountZhCN } from "./messages/areas/account/zh-CN";
import { personalAppearanceMessages } from "./personal-appearance-messages";
import { personalAvatarMessages } from "./personal-avatar-messages";
import { membershipMessages } from "./membership-messages";

export type LazyI18nArea = "canvasPage" | "canvasA" | "canvasB" | "canvasC" | "drama" | "ecommerce";

const zhCNLazyAreaLoaders: Record<LazyI18nArea, () => Promise<Record<string, unknown>>> = {
    canvasPage: () => import("./messages/areas/canvasPage/zh-CN").then((m) => m.zhCN),
    canvasA: () => import("./messages/areas/canvasA/zh-CN").then((m) => m.zhCN),
    canvasB: () => import("./messages/areas/canvasB/zh-CN").then((m) => m.zhCN),
    canvasC: () => import("./messages/areas/canvasC/zh-CN").then((m) => m.zhCN),
    drama: () => import("./messages/areas/drama/zh-CN").then((m) => m.zhCN),
    ecommerce: () => import("./messages/areas/ecommerce/zh-CN").then((m) => m.zhCN),
};

const loadedZhCNAreas = new Set<LazyI18nArea>();
const loadingZhCNAreas = new Map<LazyI18nArea, Promise<void>>();

function buildInitialZhCNTranslation() {
    return {
        ...zhCN,
        personalAppearance: personalAppearanceMessages["zh-CN"],
        personalAvatar: personalAvatarMessages["zh-CN"],
        membership: membershipMessages["zh-CN"],
        create: createZhCN,
        library: libraryZhCN,
        account: accountZhCN,
    };
}

/**
 * 按业务模块按需加载中文词典分区（画布 / 短剧 / 电商等），避免把非首屏词典塞进初始启动包。
 */
export async function ensureI18nAreasLoaded(areas: readonly LazyI18nArea[]): Promise<void> {
    if (!areas.length) return;
    await Promise.all(
        areas.map((area) => {
            if (loadedZhCNAreas.has(area)) return Promise.resolve();
            const inflight = loadingZhCNAreas.get(area);
            if (inflight) return inflight;
            const promise = zhCNLazyAreaLoaders[area]()
                .then((catalog) => {
                    i18n.addResourceBundle("zh-CN", "translation", { [area]: catalog }, true, true);
                    loadedZhCNAreas.add(area);
                })
                .finally(() => {
                    loadingZhCNAreas.delete(area);
                });
            loadingZhCNAreas.set(area, promise);
            return promise;
        }),
    );
}

export function isI18nAreaLoaded(area: LazyI18nArea): boolean {
    return loadedZhCNAreas.has(area);
}

const initialResources: Resource = {
    "zh-CN": { translation: buildInitialZhCNTranslation() },
};

const loadedLocales = new Set<AppLocale>(["zh-CN"]);
const loadingLocales = new Map<AppLocale, Promise<void>>();

async function loadLocaleBundle(code: AppLocale): Promise<Record<string, unknown>> {
    switch (code) {
        case "en-US": {
            const [core, create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce] = await Promise.all([
                import("./messages/en-US").then((m) => m.enUS),
                import("./messages/areas/create/en-US").then((m) => m.enUS),
                import("./messages/areas/library/en-US").then((m) => m.enUS),
                import("./messages/areas/account/en-US").then((m) => m.enUS),
                import("./messages/areas/canvasPage/en-US").then((m) => m.enUS),
                import("./messages/areas/canvasA/en-US").then((m) => m.enUS),
                import("./messages/areas/canvasB/en-US").then((m) => m.enUS),
                import("./messages/areas/canvasC/en-US").then((m) => m.enUS),
                import("./messages/areas/drama/en-US").then((m) => m.enUS),
                import("./messages/areas/ecommerce/en-US").then((m) => m.enUS),
            ]);
            return { ...core, personalAppearance: personalAppearanceMessages[code], personalAvatar: personalAvatarMessages[code], membership: membershipMessages[code], create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce };
        }
        case "fr-FR": {
            const [core, create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce] = await Promise.all([
                import("./messages/fr-FR").then((m) => m.frFR),
                import("./messages/areas/create/fr-FR").then((m) => m.frFR),
                import("./messages/areas/library/fr-FR").then((m) => m.frFR),
                import("./messages/areas/account/fr-FR").then((m) => m.frFR),
                import("./messages/areas/canvasPage/fr-FR").then((m) => m.frFR),
                import("./messages/areas/canvasA/fr-FR").then((m) => m.frFR),
                import("./messages/areas/canvasB/fr-FR").then((m) => m.frFR),
                import("./messages/areas/canvasC/fr-FR").then((m) => m.frFR),
                import("./messages/areas/drama/fr-FR").then((m) => m.frFR),
                import("./messages/areas/ecommerce/fr-FR").then((m) => m.frFR),
            ]);
            return { ...core, personalAppearance: personalAppearanceMessages[code], personalAvatar: personalAvatarMessages[code], membership: membershipMessages[code], create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce };
        }
        case "de-DE": {
            const [core, create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce] = await Promise.all([
                import("./messages/de-DE").then((m) => m.deDE),
                import("./messages/areas/create/de-DE").then((m) => m.deDE),
                import("./messages/areas/library/de-DE").then((m) => m.deDE),
                import("./messages/areas/account/de-DE").then((m) => m.deDE),
                import("./messages/areas/canvasPage/de-DE").then((m) => m.deDE),
                import("./messages/areas/canvasA/de-DE").then((m) => m.deDE),
                import("./messages/areas/canvasB/de-DE").then((m) => m.deDE),
                import("./messages/areas/canvasC/de-DE").then((m) => m.deDE),
                import("./messages/areas/drama/de-DE").then((m) => m.deDE),
                import("./messages/areas/ecommerce/de-DE").then((m) => m.deDE),
            ]);
            return { ...core, personalAppearance: personalAppearanceMessages[code], personalAvatar: personalAvatarMessages[code], membership: membershipMessages[code], create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce };
        }
        case "ja-JP": {
            const [core, create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce] = await Promise.all([
                import("./messages/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/create/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/library/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/account/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/canvasPage/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/canvasA/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/canvasB/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/canvasC/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/drama/ja-JP").then((m) => m.jaJP),
                import("./messages/areas/ecommerce/ja-JP").then((m) => m.jaJP),
            ]);
            return { ...core, personalAppearance: personalAppearanceMessages[code], personalAvatar: personalAvatarMessages[code], membership: membershipMessages[code], create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce };
        }
        case "ko-KR": {
            const [core, create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce] = await Promise.all([
                import("./messages/ko-KR").then((m) => m.koKR),
                import("./messages/areas/create/ko-KR").then((m) => m.koKR),
                import("./messages/areas/library/ko-KR").then((m) => m.koKR),
                import("./messages/areas/account/ko-KR").then((m) => m.koKR),
                import("./messages/areas/canvasPage/ko-KR").then((m) => m.koKR),
                import("./messages/areas/canvasA/ko-KR").then((m) => m.koKR),
                import("./messages/areas/canvasB/ko-KR").then((m) => m.koKR),
                import("./messages/areas/canvasC/ko-KR").then((m) => m.koKR),
                import("./messages/areas/drama/ko-KR").then((m) => m.koKR),
                import("./messages/areas/ecommerce/ko-KR").then((m) => m.koKR),
            ]);
            return { ...core, personalAppearance: personalAppearanceMessages[code], personalAvatar: personalAvatarMessages[code], membership: membershipMessages[code], create, library, account, canvasPage, canvasA, canvasB, canvasC, drama, ecommerce };
        }
        default:
            return buildInitialZhCNTranslation();
    }
}

export async function ensureLocaleLoaded(code: AppLocale): Promise<void> {
    if (loadedLocales.has(code)) return;
    const inflight = loadingLocales.get(code);
    if (inflight) return inflight;
    const promise = loadLocaleBundle(code)
        .then((bundle) => {
            i18n.addResourceBundle(code, "translation", bundle, true, true);
            loadedLocales.add(code);
        })
        .finally(() => {
            loadingLocales.delete(code);
        });
    loadingLocales.set(code, promise);
    return promise;
}

/**
 * 应用唯一的 i18next 实例：默认简体中文同步内联，其余 5 国语言按需异步加载，首屏立减 ~1 MB。
 */
export const i18n = i18next.createInstance();

const initialLocale = useLocaleStore.getState().locale;
void i18n.use(initReactI18next).init({
    resources: initialResources,
    lng: loadedLocales.has(initialLocale) ? initialLocale : DEFAULT_LOCALE,
    fallbackLng: DEFAULT_LOCALE,
    initAsync: false,
    returnNull: false,
    interpolation: { escapeValue: false },
});

let localeSwitchSeq = 0;

if (initialLocale !== DEFAULT_LOCALE) {
    const seq = ++localeSwitchSeq;
    void ensureLocaleLoaded(initialLocale).then(() => {
        if (seq !== localeSwitchSeq || useLocaleStore.getState().locale !== initialLocale) return;
        void i18n.changeLanguage(initialLocale);
    });
}

useLocaleStore.subscribe((state, previous) => {
    if (state.locale !== previous.locale) {
        const target = state.locale;
        const seq = ++localeSwitchSeq;
        // 已加载语言（含默认简体中文）同步立即生效，彻底避免异步迟到回调把当前语言盖回旧语言。
        if (loadedLocales.has(target)) {
            void i18n.changeLanguage(target);
            return;
        }
        void ensureLocaleLoaded(target).then(() => {
            if (seq !== localeSwitchSeq || useLocaleStore.getState().locale !== target) return;
            void i18n.changeLanguage(target);
        });
    }
});

/** 当前界面语言；用于 Intl 日期与数字格式化。 */
export function currentLocale(): AppLocale {
    return useLocaleStore.getState().locale;
}

/** 非组件代码（服务层、工具函数）使用的翻译函数。 */
export function translate(key: string, options?: Record<string, unknown>): string {
    return i18n.t(key, options) as string;
}

/**
 * 用户切换界面语言：保存偏好后整页刷新，确保模块级文案与动态语言包一致。
 */
export function switchLocale(next: AppLocale) {
    if (next === currentLocale()) return;
    useLocaleStore.getState().setLocale(next);
    if (typeof window !== "undefined") window.location.reload();
}
