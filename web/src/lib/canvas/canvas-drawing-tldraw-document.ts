type DrawingImageSource = {
    dataUrl: string;
    width: number;
    height: number;
    mimeType: string;
    name: string;
};

/**
 * 画布白板已统一收口至 Excalidraw，不再依赖 tldraw。
 * 保留签名导出以兼容历史调用点。
 */
export async function createTldrawDrawingFromImage(_source: DrawingImageSource): Promise<{ snapshot: unknown; pageId: string }> {
    throw new Error("当前版本已统一使用 Excalidraw 白板，请使用 Excalidraw 创建图片绘图节点");
}
