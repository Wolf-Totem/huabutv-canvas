import { useSyncExternalStore } from "react";

import { useEffectiveSkin } from "@/stores/use-appearance-preferences-store";
import { subscribeThemePacks, themePackFor, themePackRegistryVersion } from "./registry";
import type { ThemePack } from "./types";

/** 响应式读取当前生效皮肤对应的主题包（含按需懒加载完成后的自动刷新）。 */
export function useThemePack(): ThemePack | undefined {
    useSyncExternalStore(subscribeThemePacks, themePackRegistryVersion, themePackRegistryVersion);
    return themePackFor(useEffectiveSkin().id);
}
