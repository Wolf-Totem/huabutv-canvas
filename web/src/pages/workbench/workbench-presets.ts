import type { WorkbenchKind, WorkbenchTool } from "@/services/api/workbench";

import { workbenchCategoryLabel } from "./workbench-catalog";

/**
 * 电商出品的页面级预设：画幅用途提示、灵感短语与场景细分。
 * 这些只是帮助用户更快写出可用的提示词和选对画幅，最终参数仍以所选模型能力为准。
 */

export type RatioUsage = { label: string; title: string };

const IMAGE_RATIO_USAGE: Record<string, RatioUsage> = {
    "1:1": { label: "方图", title: "头像、封面与正方形构图" },
    "3:4": { label: "人像竖图", title: "人物特写、小红书图文与竖版插画" },
    "4:3": { label: "经典横幅", title: "经典胶片画幅与叙事构图" },
    "9:16": { label: "竖屏全屏", title: "手机壁纸、竖屏分镜与短视频封面" },
    "16:9": { label: "电影横屏", title: "影视分镜、电脑壁纸与横屏封面" },
    "2:3": { label: "竖版海报", title: "电影海报与竖版角色立绘" },
    "3:2": { label: "横版摄影", title: "全画幅相机标准摄影比例" },
    "4:5": { label: "社媒竖图", title: "社交平台信息流竖版构图" },
    "5:4": { label: "经典画幅", title: "中画幅摄影与视觉陈列" },
    "21:9": { label: "宽银幕", title: "电影宽银幕横幅与全景大场景" },
};

const VIDEO_RATIO_USAGE: Record<string, RatioUsage> = {
    "9:16": { label: "竖屏短剧", title: "手机竖屏短剧、动态海报与短视频" },
    "1:1": { label: "方屏视频", title: "正方形循环动画与社交动态" },
    "3:4": { label: "竖版镜头", title: "竖版人物镜头与种草短片" },
    "4:3": { label: "复古横屏", title: "经典影视 4:3 复古比例" },
    "16:9": { label: "标准宽屏", title: "影视成片、横屏短片与演示视频" },
    "21:9": { label: "电影宽银幕", title: "电影片头与大银幕宽画幅镜头" },
    adaptive: { label: "跟随参考", title: "按参考素材的原始画幅生成" },
};

function normalizedRatio(value: string) {
    return value.trim().replace("：", ":");
}

export function workbenchRatioUsage(kind: WorkbenchKind, ratio: string): RatioUsage | undefined {
    const key = normalizedRatio(ratio);
    return kind === "image" ? IMAGE_RATIO_USAGE[key] : VIDEO_RATIO_USAGE[key];
}

export const WORKBENCH_SPEC_TIPS: Record<WorkbenchKind, string> = {
    image: "竖屏人像/海报常用 3:4 或 9:16；影视分镜与桌面构图推荐 16:9、2K 以上。",
    video: "电影感横屏推荐 16:9、720p/1080p；竖屏短剧推荐 9:16，上传首尾帧可精准控制转场。",
};

export type InspirationGroup = { key: string; label: string; phrases: string[] };

export const WORKBENCH_INSPIRATIONS: Record<WorkbenchKind, InspirationGroup[]> = {
    image: [
        { key: "scene", label: "场景", phrases: ["雨夜霓虹都市街道", "清晨森林雾气光柱", "赛博朋克天台", "极简建筑光影空间", "古风庭院飞雪", "海岸落日余晖"] },
        { key: "light", label: "光线", phrases: ["电影级侧逆光", "丁达尔体积光", "柔和自然窗光", "高对比明暗布光", "暖金黄金时刻", "清冷月光轮廓"] },
        { key: "composition", label: "构图", phrases: ["居中特写景别", "三分法电影构图", "低角度仰拍张力", "大景深环境叙事", "微距质感细节", "对称建筑透视"] },
        { key: "style", label: "风格", phrases: ["35mm 柯达胶片感", "写实电影质感", "新海诚二次元光影", "暗黑赛博美学", "东方水墨国风", "皮克斯 3D 渲染"] },
    ],
    video: [
        { key: "camera", label: "运镜", phrases: ["镜头缓慢推进特写", "360° 环绕主体运镜", "平稳横向摇镜", "航拍缓慢拉升", "固定机位氛围凝视", "低角度手持跟拍"] },
        { key: "rhythm", label: "动态", phrases: ["微风拂动发丝与衣角", "镜头丝滑一镜到底", "慢动作电影升格", "结尾稳稳定格 1 秒"] },
        { key: "light", label: "光影", phrases: ["柔和电影布光", "流光缓慢扫过画面", "霓虹雨夜倒影", "侧逆光勾勒人物轮廓"] },
        { key: "mood", label: "氛围", phrases: ["史诗电影质感", "治愈清新日系", "悬疑暗调氛围", "科幻未来感", "温暖怀旧胶片"] },
    ],
};

export type SceneFacet = { key: string; label: string; keywords: string[] };

export const WORKBENCH_SCENE_FACETS: Record<WorkbenchKind, SceneFacet[]> = {
    image: [
        { key: "hero", label: "主图白底", keywords: ["主图", "白底", "柔影", "换背景", "陈列", "套系"] },
        { key: "model", label: "模特上身", keywords: ["模特", "上身", "上脚", "佩戴", "手持", "穿搭"] },
        { key: "detail", label: "细节材质", keywords: ["细节", "微距", "质地", "面料", "工艺", "尺寸", "色号"] },
        { key: "scene", label: "场景氛围", keywords: ["场景", "氛围", "空间", "生活方式", "静物", "软装", "故事"] },
        { key: "marketing", label: "详情营销", keywords: ["详情", "活动", "海报", "广告", "封面", "卖点", "变体"] },
    ],
    video: [
        { key: "showcase", label: "商品展示", keywords: ["英雄", "环绕", "推进", "揭示", "聚光", "静帧", "收尾"] },
        { key: "model", label: "模特动态", keywords: ["模特", "步态", "通勤", "转身", "面料"] },
        { key: "detail", label: "细节特写", keywords: ["微距", "细节", "特写", "微光", "滴管", "喷雾", "热气"] },
        { key: "usage", label: "使用演示", keywords: ["使用", "开箱", "冲煮", "功能", "演示"] },
        { key: "ads", label: "短视频投放", keywords: ["钩子", "竖屏", "对照", "短片"] },
    ],
};

function toolSearchText(tool: WorkbenchTool) {
    return `${tool.name} ${tool.subtitle || ""} ${tool.description || ""} ${(tool.searchKeywords || []).join(" ")}`.toLocaleLowerCase();
}

export function toolMatchesFacet(tool: WorkbenchTool, facet: SceneFacet) {
    const name = `${tool.name} ${tool.subtitle || ""}`.toLocaleLowerCase();
    return facet.keywords.some((keyword) => name.includes(keyword.toLocaleLowerCase()));
}

export function filterWorkbenchTools(tools: WorkbenchTool[], category: string, query: string, facet?: SceneFacet) {
    const normalized = query.trim().toLocaleLowerCase();
    return tools.filter(
        (tool) =>
            (category === "all" || (category === "recommended" ? tool.recommended || tool.categoryId === category : tool.categoryId === category)) &&
            (!facet || toolMatchesFacet(tool, facet)) &&
            (!normalized || `${toolSearchText(tool)} ${workbenchCategoryLabel(tool.categoryId).toLocaleLowerCase()}`.includes(normalized)),
    );
}

/** 页面里电商分类优先；后台目录的原始顺序不变。未知分类排在最后。 */
const PAGE_CATEGORY_ORDER = ["recommended", "ecommerce", "product", "people", "scene", "enhancement", "short-video", "drama-character", "drama-scene", "storyboard"];

export function workbenchPageCategories(tools: WorkbenchTool[]) {
    const present = new Set(tools.map((tool) => tool.categoryId));
    const hasRecommended = tools.some((tool) => tool.recommended);
    const known = PAGE_CATEGORY_ORDER.filter((id) => (id === "recommended" ? hasRecommended : present.has(id)));
    const unknown = [...present].filter((id) => !PAGE_CATEGORY_ORDER.includes(id));
    return [...known, ...unknown].map((value) => ({ value, label: value === "recommended" ? "推荐" : workbenchCategoryLabel(value) }));
}

/** 快捷场景：后台标为推荐的电商工具优先，其次电商与商品分类。 */
export function workbenchQuickTools(tools: WorkbenchTool[], limit = 6) {
    const score = (tool: WorkbenchTool) => (tool.recommended ? 0 : 2) + (tool.categoryId === "ecommerce" || tool.categoryId === "product" ? 0 : 1);
    return [...tools].sort((a, b) => score(a) - score(b) || (a.recommendationOrder ?? a.sortOrder) - (b.recommendationOrder ?? b.sortOrder)).slice(0, limit);
}

export type SceneTone = "product" | "people" | "scene" | "detail" | "marketing" | "video" | "creative";

const SCENE_TONE_RULES: Array<[SceneTone, RegExp]> = [
    ["people", /模特|人物|上身|上脚|穿搭|佩戴|手持/],
    ["detail", /细节|微距|质地|面料|工艺|特写/],
    ["marketing", /详情|活动|海报|广告|封面|卖点|钩子/],
    ["scene", /场景|氛围|空间|背景|生活|静物/],
    ["product", /主图|商品|白底|电商|包装|陈列|套图/],
];

/**
 * 场景图标与分类色：只用于工具字形 tile，按钮和选中态仍用全站中性色。
 * 先按名称判断，名称没有线索时才看副标题；说明里常出现“细节”“背景”等泛化词，不能决定分类。
 */
export function workbenchSceneTone(tool: WorkbenchTool | null, kind: WorkbenchKind): SceneTone {
    if (!tool) return "creative";
    for (const source of [tool.name, isModelIdLike(tool.subtitle) ? "" : tool.subtitle || ""]) {
        const match = SCENE_TONE_RULES.find(([, pattern]) => pattern.test(source));
        if (match) return match[0];
    }
    return kind === "video" ? "video" : "creative";
}

/** 后台副标题有时误填成模型 ID，展示时回退到说明文字，避免把内部标识露给用户。 */
export function isModelIdLike(value: string | undefined) {
    if (!value) return true;
    const normalized = value.trim();
    if (!normalized) return true;
    return /^[a-z0-9][a-z0-9._-]{1,40}$/i.test(normalized) && /[._-]/.test(normalized);
}

export function workbenchToolSubtitle(tool: WorkbenchTool) {
    return isModelIdLike(tool.subtitle) ? tool.description || "" : tool.subtitle || tool.description || "";
}
