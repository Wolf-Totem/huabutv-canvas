import { ensureI18nAreasLoaded } from "@/i18n";
import type { FeatureModuleManifest } from "./types";

function normalizePathname(pathnameOrSlug: string): string {
    const clean = pathnameOrSlug.split(/[?#]/, 1)[0].trim();
    if (!clean) return "/";
    return clean.startsWith("/") ? clean : `/${clean}`;
}

function matchesPrefix(pathname: string, prefix: string): boolean {
    if (prefix === "/") return pathname === "/";
    return pathname === prefix || pathname.startsWith(`${prefix}/`);
}

export class FeatureModuleRegistry {
    private readonly modules = new Map<string, FeatureModuleManifest>();

    register(manifest: FeatureModuleManifest): void {
        const id = manifest.id.trim();
        if (!id) throw new Error("Feature module id must not be empty");
        if (this.modules.has(id)) throw new Error(`Feature module "${id}" is already registered`);
        this.modules.set(id, manifest);
        // 自动把模块声明的按需中文词典挂接到所属的每一个懒加载页面入口，
        // 无论直接打开链接还是悬停预加载，词典都会与页面代码并行就绪。
        if (manifest.i18nAreas?.length && manifest.pages?.length) {
            const areas = manifest.i18nAreas;
            for (const page of manifest.pages) {
                page.addBeforeLoad(() => ensureI18nAreasLoaded(areas));
            }
        }
    }

    registerAll(manifests: readonly FeatureModuleManifest[]): void {
        for (const manifest of manifests) this.register(manifest);
    }

    list(): FeatureModuleManifest[] {
        return [...this.modules.values()];
    }

    get(id: string): FeatureModuleManifest | undefined {
        return this.modules.get(id);
    }

    /** 按最长前缀匹配路径对应的功能模块（例如 /plugins/eagle 优先于 /plugins）。 */
    matchPath(pathnameOrSlug: string): FeatureModuleManifest | undefined {
        const pathname = normalizePathname(pathnameOrSlug);
        let best: FeatureModuleManifest | undefined;
        let bestLen = -1;
        for (const mod of this.modules.values()) {
            for (const prefix of mod.routePrefixes) {
                if (matchesPrefix(pathname, prefix) && prefix.length > bestLen) {
                    best = mod;
                    bestLen = prefix.length;
                }
            }
        }
        return best;
    }

    /** 预加载路径对应模块的代码块与按需中文词典，不抛异常打断交互。 */
    preloadByPath(pathnameOrSlug: string): void {
        const pathname = normalizePathname(pathnameOrSlug);
        const matched = this.matchPath(pathname);
        if (!matched) return;
        if (matched.i18nAreas?.length) {
            void ensureI18nAreasLoaded(matched.i18nAreas).catch(() => undefined);
        }
        matched.preload?.(pathname);
    }

    /** 列出仍依赖遗留 AntD 壳层的模块清单，用于二期前台清零追踪。 */
    listLegacyAntdModules(): FeatureModuleManifest[] {
        return this.list().filter((mod) => mod.legacyAntd);
    }
}

export const featureModuleRegistry = new FeatureModuleRegistry();
