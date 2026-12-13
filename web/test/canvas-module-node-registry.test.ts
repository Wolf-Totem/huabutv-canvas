import { describe, expect, test } from "bun:test";

import { canvasLayoutLane } from "@/lib/canvas/canvas-layout";
import { canvasNodeRegistry, CanvasNodeRegistry } from "@/modules/canvas/node-registry";
import { CanvasNodeType, type CanvasNodeData } from "@/types/canvas";

function makeNode(type: CanvasNodeType): CanvasNodeData {
    return {
        id: `n-${type}`,
        type,
        position: { x: 0, y: 0 },
        width: 320,
        height: 240,
        title: type,
        metadata: {},
    };
}

describe("canvas node module registry", () => {
    test("registers every built-in CanvasNodeType with consistent layout lanes", () => {
        const allTypes = Object.values(CanvasNodeType);
        for (const type of allTypes) {
            const descriptor = canvasNodeRegistry.get(type);
            expect(descriptor).toBeDefined();
            expect(descriptor?.label.length).toBeGreaterThan(0);
            expect(canvasLayoutLane(makeNode(type))).toBe(descriptor?.layoutLane);
        }

        expect(canvasNodeRegistry.isMediaType(CanvasNodeType.Image)).toBe(true);
        expect(canvasNodeRegistry.isMediaType(CanvasNodeType.Video)).toBe(true);
        expect(canvasNodeRegistry.isMediaType(CanvasNodeType.Audio)).toBe(true);
        expect(canvasNodeRegistry.isMediaType(CanvasNodeType.Text)).toBe(false);
        expect(canvasNodeRegistry.isContainerType(CanvasNodeType.Frame)).toBe(true);
        expect(canvasNodeRegistry.getGenerationMode(CanvasNodeType.Audio)).toBe("audio");
    });

    test("supports registering custom plugin node types dynamically", () => {
        const reg = new CanvasNodeRegistry();
        reg.register({
            type: "plugin:3d-mesh" as CanvasNodeType,
            label: "3D 模型节点",
            category: "media",
            layoutLane: "image",
            supportsContextMenuCreate: true,
            participatesInLayout: true,
        });
        expect(reg.get("plugin:3d-mesh")?.label).toBe("3D 模型节点");
        expect(reg.getLayoutLane("plugin:3d-mesh")).toBe("image");
        expect(reg.listCreatable().some((item) => item.type === "plugin:3d-mesh")).toBe(true);
    });
});
