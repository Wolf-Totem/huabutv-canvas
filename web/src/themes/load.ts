// 主题包改为按需懒加载：默认经典皮肤不再被迫把龙影水墨/云鹤仙馆等巨型 CSS 与字体打进首屏。
const themeLoaders = import.meta.glob("./*/index.ts");
const loadedThemePacks = new Set<string>();

export async function ensureThemePackLoaded(skinId?: string | null): Promise<boolean> {
    if (!skinId || skinId === "classic" || loadedThemePacks.has(skinId)) return false;
    const key = `./${skinId}/index.ts`;
    const loader = themeLoaders[key];
    if (!loader) return false;
    await loader();
    loadedThemePacks.add(skinId);
    return true;
}
