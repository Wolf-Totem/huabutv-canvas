export type ModalStyleId = "nebula" | "frost" | "obsidian" | "velvet";

export const DEFAULT_MODAL_STYLE: ModalStyleId = "nebula";

const MODAL_STYLE_CACHE_KEY = "huabutv:modal_style";

export type ModalStyleOption = {
    id: ModalStyleId;
    code: "D" | "A" | "B" | "C";
    name: string;
    englishName: string;
    tagline: string;
    description: string;
    recommended?: boolean;
};

export const MODAL_STYLE_OPTIONS: readonly ModalStyleOption[] = [
    {
        id: "nebula",
        code: "D",
        name: "冰青流光画布",
        englishName: "Nebula Silk",
        tagline: "墨蓝深底 · 顶部一缕冰青光丝",
        description: "简约顺滑中带一缕克制的冰青微光边界，层次利落、AI 影视创作平台辨识度最高。",
        recommended: true,
    },
    {
        id: "frost",
        code: "A",
        name: "极光轻雾玻璃",
        englishName: "Aero Frost",
        tagline: "通透磨砂 · 银白折光棱线",
        description: "半透深灰磨砂玻璃搭配顶部柔和折光边界与轻盈弹性缩放，通透高级、边界一眼清晰。",
    },
    {
        id: "obsidian",
        code: "B",
        name: "曜石精工双环",
        englishName: "Obsidian Rim",
        tagline: "双层精密包边 · 利落克制",
        description: "深石墨实体面板外套极细冷钛双环包边，专业效率软件质感、久看不腻。",
    },
    {
        id: "velvet",
        code: "C",
        name: "静谧浮雕画室",
        englishName: "Velvet Studio",
        tagline: "深炭缎面 · 温润柔和分层",
        description: "高明度深炭缎面实体底自然浮出暗黑背景，无多余高光，阅读长文与表格最不累眼。",
    },
];

const VALID_MODAL_STYLES = new Set<string>(MODAL_STYLE_OPTIONS.map((item) => item.id));

export function normalizeModalStyle(value: unknown): ModalStyleId {
    if (typeof value !== "string") return DEFAULT_MODAL_STYLE;
    const trimmed = value.trim().toLowerCase();
    return VALID_MODAL_STYLES.has(trimmed) ? (trimmed as ModalStyleId) : DEFAULT_MODAL_STYLE;
}

export function modalStyleOption(id?: unknown): ModalStyleOption {
    const resolved = normalizeModalStyle(id);
    return MODAL_STYLE_OPTIONS.find((item) => item.id === resolved) || MODAL_STYLE_OPTIONS[0];
}

export function readCachedModalStyle(): ModalStyleId {
    if (typeof localStorage === "undefined") return DEFAULT_MODAL_STYLE;
    try {
        return normalizeModalStyle(localStorage.getItem(MODAL_STYLE_CACHE_KEY));
    } catch {
        return DEFAULT_MODAL_STYLE;
    }
}

export function applyModalStyle(style: unknown, targetDocument: Document | undefined = typeof document === "undefined" ? undefined : document, persistCache = true): ModalStyleId {
    const resolved = normalizeModalStyle(style);
    if (targetDocument?.documentElement) {
        targetDocument.documentElement.dataset.modalStyle = resolved;
    }
    if (persistCache && typeof localStorage !== "undefined") {
        try {
            localStorage.setItem(MODAL_STYLE_CACHE_KEY, resolved);
        } catch {
            // ignore storage errors
        }
    }
    return resolved;
}
