import { registerThemePack } from "./registry";
import { LONGYING_INK_SKIN, LONGYING_INK_SKIN_ID } from "./longying-ink/skin";
import { YUNHE_XIANGUAN_SKIN, YUNHE_XIANGUAN_SKIN_ID } from "./yunhe-xianguan/skin";

// 首屏仅登记极轻量皮肤元数据（不含任何 CSS 与字体，体积 <1KB），确保设置页选项列表与皮肤选择始终可用；
// 重型主题样式、字体与画布装饰组件仍保持按需懒加载，默认经典/即梦皮肤零额外下载。
registerThemePack({ id: LONGYING_INK_SKIN_ID, name: "龙影水墨", skin: LONGYING_INK_SKIN });
registerThemePack({ id: YUNHE_XIANGUAN_SKIN_ID, name: "云鹤仙观", skin: YUNHE_XIANGUAN_SKIN });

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
