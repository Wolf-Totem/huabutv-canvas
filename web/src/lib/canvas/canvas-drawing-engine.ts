import type { CanvasNodeData } from "@/types/canvas";

export type CanvasDrawingEngine = "tldraw" | "excalidraw";

export type CanvasDrawingEngineSetting = {
    defaultEngine: CanvasDrawingEngine;
    tldrawLicenseKey?: string;
    configured?: boolean;
    updatedBy?: string;
    createdAt?: string;
    updatedAt?: string;
};

export const DEFAULT_DRAWING_ENGINE: CanvasDrawingEngine = "excalidraw";

export function drawingEngineForNode(node?: Pick<CanvasNodeData, "metadata"> | null): CanvasDrawingEngine {
    return node?.metadata?.drawingEngine === "tldraw" ? "tldraw" : "excalidraw";
}

export function resolveTldrawLicenseKey(configuredLicenseKey?: string) {
    return configuredLicenseKey?.trim() || import.meta.env.VITE_TLDRAW_LICENSE_KEY?.trim() || undefined;
}

export function isDrawingEngineAvailable(engine: CanvasDrawingEngine, _configuredLicenseKey?: string) {
    return engine === "excalidraw";
}

export function drawingEngineLabel(engine: CanvasDrawingEngine) {
    return engine === "excalidraw" ? "Excalidraw" : "tldraw";
}
