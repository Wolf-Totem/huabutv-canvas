import { forwardRef, useEffect, useImperativeHandle } from "react";
import type { CanvasDrawingEditorHandle, CanvasDrawingEditorProps } from "@/components/canvas/canvas-drawing-editor-types";

/**
 * 画布已统一收口至单一白板引擎 Excalidraw，移除了 tldraw 重型依赖。
 * 保留轻量兼容占位组件以防旧版 tldraw 历史节点打开时崩溃。
 */
export const CanvasDrawingTldrawEditor = forwardRef<CanvasDrawingEditorHandle, CanvasDrawingEditorProps>(function CanvasDrawingTldrawEditor({ onReady }, ref) {
    useEffect(() => {
        onReady();
    }, [onReady]);

    useImperativeHandle(ref, () => ({
        createSave: async () => {
            throw new Error("当前版本已统一使用 Excalidraw 白板，不再支持保存旧版 tldraw 绘图节点");
        },
    }));

    return (
        <div className="flex h-full w-full flex-col items-center justify-center gap-2 p-8 text-center text-sm text-muted-foreground">
            <p className="font-medium text-foreground">白板引擎已统一为 Excalidraw</p>
            <p>为保持前端轻量化，本项目已移除 tldraw 依赖；请新建 Excalidraw 绘图节点继续创作。</p>
        </div>
    );
});
