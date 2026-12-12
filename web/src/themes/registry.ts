import type { ThemePack } from "./types";

const packs = new Map<string, ThemePack>();
const listeners = new Set<() => void>();
let registryVersion = 0;

/** 主题包在自己的 index.ts 里调用；同一 id 重复登记时以后一次为准并通知订阅组件更新。 */
export function registerThemePack(pack: ThemePack) {
    packs.set(pack.id, pack);
    registryVersion += 1;
    listeners.forEach((listener) => listener());
}

export function subscribeThemePacks(listener: () => void) {
    listeners.add(listener);
    return () => {
        listeners.delete(listener);
    };
}

export function themePackRegistryVersion() {
    return registryVersion;
}

export function themePackFor(skinId: string | null | undefined): ThemePack | undefined {
    return skinId ? packs.get(skinId) : undefined;
}

export function registeredThemePacks(): ThemePack[] {
    return [...packs.values()];
}
