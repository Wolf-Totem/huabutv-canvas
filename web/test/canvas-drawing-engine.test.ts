import { describe, expect, it } from "bun:test";

import { drawingEngineForNode } from "../src/lib/canvas/canvas-drawing-engine";
import { summarizeCanvasDrawing } from "../src/lib/canvas/canvas-drawing-storage";

describe("canvas drawing engines", () => {
    it("defaults drawings without an explicit engine to unified excalidraw", () => {
        expect(drawingEngineForNode({ metadata: {} } as never)).toBe("excalidraw");
        expect(drawingEngineForNode({ metadata: { drawingEngine: "excalidraw" } } as never)).toBe("excalidraw");
        expect(drawingEngineForNode({ metadata: { drawingEngine: "tldraw" } } as never)).toBe("tldraw");
    });

    it("summarizes Excalidraw elements without deleted records", () => {
        expect(
            summarizeCanvasDrawing("excalidraw", {
                elements: [
                    { id: "visible", isDeleted: false },
                    { id: "deleted", isDeleted: true },
                ],
            }),
        ).toEqual({ shapeCount: 1, pageCount: 1 });
    });

    it("keeps the legacy tldraw snapshot summary", () => {
        expect(
            summarizeCanvasDrawing("tldraw", {
                store: { "page:1": { typeName: "page" }, "shape:1": { typeName: "shape" } },
            }),
        ).toEqual({ shapeCount: 1, pageCount: 1 });
    });
});
