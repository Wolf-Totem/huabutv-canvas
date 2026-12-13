import { CanvasNodeType, type CanvasGenerationMode, type CanvasNodeTypeId } from "@/types/canvas";

export type CanvasNodeCategory = "media" | "writing" | "container" | "tool" | "workflow";
export type CanvasNodeLayoutLane = "text" | "image" | "video" | "audio";

/**
 * 画布节点类型注册清单：
 * 统一声明每个画布节点的分类、生成模态、媒体属性、自动排布泳道与右键新建元数据。
 * 以后新增新模态（如 3D、数字人、口型驱动或插件节点）只需注册一份描述，不必满仓库散落 if/switch。
 */
export interface CanvasNodeDescriptor {
    type: CanvasNodeTypeId;
    label: string;
    category: CanvasNodeCategory;
    layoutLane: CanvasNodeLayoutLane;
    generationMode?: CanvasGenerationMode;
    isMedia?: boolean;
    isContainer?: boolean;
    supportsContextMenuCreate?: boolean;
    participatesInLayout?: boolean;
}

const BUILTIN_CANVAS_NODES: readonly CanvasNodeDescriptor[] = [
    {
        type: CanvasNodeType.Text,
        label: "文本节点",
        category: "writing",
        layoutLane: "text",
        generationMode: "text",
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Image,
        label: "图片节点",
        category: "media",
        layoutLane: "image",
        generationMode: "image",
        isMedia: true,
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Video,
        label: "视频节点",
        category: "media",
        layoutLane: "video",
        generationMode: "video",
        isMedia: true,
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Audio,
        label: "音频节点",
        category: "media",
        layoutLane: "audio",
        generationMode: "audio",
        isMedia: true,
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Drawing,
        label: "涂鸦绘图节点",
        category: "media",
        layoutLane: "image",
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Script,
        label: "分镜脚本节点",
        category: "writing",
        layoutLane: "text",
        supportsContextMenuCreate: true,
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.BatchTable,
        label: "批量创作表节点",
        category: "workflow",
        layoutLane: "text",
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.Frame,
        label: "画布分组背板",
        category: "container",
        layoutLane: "text",
        isContainer: true,
        supportsContextMenuCreate: true,
        participatesInLayout: false,
    },
    {
        type: CanvasNodeType.Skill,
        label: "技能节点",
        category: "workflow",
        layoutLane: "text",
        participatesInLayout: false,
    },
    {
        type: CanvasNodeType.Config,
        label: "参数配置节点",
        category: "tool",
        layoutLane: "text",
        participatesInLayout: false,
    },
    {
        type: CanvasNodeType.Panorama,
        label: "全景节点",
        category: "media",
        layoutLane: "image",
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.ColorGrade,
        label: "调色节点",
        category: "tool",
        layoutLane: "image",
        participatesInLayout: true,
    },
    {
        type: CanvasNodeType.MediaConversion,
        label: "媒体转码节点",
        category: "tool",
        layoutLane: "text",
        participatesInLayout: false,
    },
];

export class CanvasNodeRegistry {
    private readonly descriptors = new Map<string, CanvasNodeDescriptor>();

    constructor(initial: readonly CanvasNodeDescriptor[] = BUILTIN_CANVAS_NODES) {
        for (const descriptor of initial) {
            this.descriptors.set(descriptor.type, descriptor);
        }
    }

    register(descriptor: CanvasNodeDescriptor): void {
        const type = String(descriptor.type).trim();
        if (!type) throw new Error("Canvas node type must not be empty");
        this.descriptors.set(type, descriptor);
    }

    get(type: CanvasNodeTypeId | string): CanvasNodeDescriptor | undefined {
        return this.descriptors.get(type);
    }

    list(): CanvasNodeDescriptor[] {
        return [...this.descriptors.values()];
    }

    listCreatable(): CanvasNodeDescriptor[] {
        return this.list().filter((item) => item.supportsContextMenuCreate);
    }

    isMediaType(type: CanvasNodeTypeId | string): boolean {
        return Boolean(this.descriptors.get(type)?.isMedia);
    }

    isContainerType(type: CanvasNodeTypeId | string): boolean {
        return Boolean(this.descriptors.get(type)?.isContainer);
    }

    getLayoutLane(type: CanvasNodeTypeId | string): CanvasNodeLayoutLane {
        return this.descriptors.get(type)?.layoutLane ?? "text";
    }

    getGenerationMode(type: CanvasNodeTypeId | string): CanvasGenerationMode | undefined {
        return this.descriptors.get(type)?.generationMode;
    }
}

export const canvasNodeRegistry = new CanvasNodeRegistry();
