import type { LazyI18nArea } from "@/i18n";
import type { PreloadableComponent } from "@/lib/preloadable-lazy";

export type ModuleCategory = "core" | "studio" | "tools" | "platform" | "account";

/**
 * 前端功能模块声明清单（Feature Manifest）：
 * 每个业务模块通过这一份清单自描述路由前缀、功能开关、按需词典分区与页面入口，
 * 注册到 FeatureModuleRegistry 时会自动把按需词典/样式加载挂接到该模块的所有懒加载页面上。
 */
export interface FeatureModuleManifest {
    id: string;
    title: string;
    category: ModuleCategory;
    routePrefixes: readonly string[];
    featureFlag?: string;
    i18nAreas?: readonly LazyI18nArea[];
    legacyAntd?: boolean;
    pages?: readonly PreloadableComponent<any>[];
    preload?: (pathname?: string) => void;
}
