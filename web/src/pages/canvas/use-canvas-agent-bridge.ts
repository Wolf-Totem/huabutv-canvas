import { useCallback, type Dispatch, type MutableRefObject, type SetStateAction } from "react";
import type { NavigateFunction, SetURLSearchParams } from "react-router";

import type { InsertAssetPayload } from "@/components/canvas/asset-picker-modal";
import type { CanvasAssetVersion } from "@/lib/canvas/canvas-asset-catalog";
import { canvasStoryboardToDramaSource } from "@/lib/canvas/drama-canvas-projection";
import { useAssetStore, type ImageAsset } from "@/stores/use-asset-store";
import type { AgentInsertedNode } from "@/stores/use-global-agent-store";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData, type Position } from "@/types/canvas";
import type { CanvasProjectView } from "./canvas-project-top-bar";

interface SimpleMessageFeedback {
    info: (content: string) => unknown;
    success: (content: string) => unknown;
    warning: (content: string) => unknown;
}

export interface UseCanvasAgentBridgeParams {
    projectId: string;
    projectTitle?: string;
    domainProjectId?: string;
    nodesRef: MutableRefObject<CanvasNodeData[]>;
    connectionsRef: MutableRefObject<CanvasConnection[]>;
    selectedNodeIdsRef: MutableRefObject<Set<string>>;
    agentFocusNodeRef: MutableRefObject<(nodeId: string) => void>;
    setNodes: (updater: CanvasNodeData[] | ((prev: CanvasNodeData[]) => CanvasNodeData[])) => void;
    setSelectedNodeIds: Dispatch<SetStateAction<Set<string>>>;
    setSelectedConnectionId: Dispatch<SetStateAction<string | null>>;
    setSearchParams: SetURLSearchParams;
    setContextMenu: (next: null) => void;
    setDialogNodeId: (nodeId: string | null) => void;
    setToolbarNodeId: (nodeId: string | null) => void;
    setHoveredNodeId: (nodeId: string | null) => void;
    message: SimpleMessageFeedback;
    navigate: NavigateFunction;
    getCanvasCenter: () => Position;
    createCanvasNode: (type: CanvasNodeType, position: Position, metadata?: Partial<CanvasNodeData["metadata"]>) => CanvasNodeData;
    createFileNode: (file: File, position: Position, targetNodeId?: string, options?: { quiet?: { nodeId: string; onError?: (details: string) => void } }) => Promise<unknown>;
    handleAssetsInsert: (payloads: InsertAssetPayload[], position?: Position) => Promise<CanvasNodeData[]>;
    createImageAssetNode: (asset: ImageAsset, position?: Position, options?: { quiet?: boolean }) => Promise<string | null>;
    handleNodeTitleChange: (nodeId: string, title: string) => void;
    setBatchPrimary: (node: CanvasNodeData) => void;
    adoptNodeMediaVersion: (nodeId: string, versionId: string) => boolean;
    setPrimaryVersion: (nodeId: string) => void;
    deleteNodes: (ids: Set<string>) => void;
}

/**
 * 画布资产视图切换、版本晋升、短剧转录以及云端 Agent 与画布之间的节点插入/回收桥接。
 */
export function useCanvasAgentBridge({
    projectId,
    projectTitle,
    domainProjectId,
    nodesRef,
    connectionsRef,
    selectedNodeIdsRef,
    agentFocusNodeRef,
    setNodes,
    setSelectedNodeIds,
    setSelectedConnectionId,
    setSearchParams,
    setContextMenu,
    setDialogNodeId,
    setToolbarNodeId,
    setHoveredNodeId,
    message,
    navigate,
    getCanvasCenter,
    createCanvasNode,
    createFileNode,
    handleAssetsInsert,
    createImageAssetNode,
    handleNodeTitleChange,
    setBatchPrimary,
    adoptNodeMediaVersion,
    setPrimaryVersion,
    deleteNodes,
}: UseCanvasAgentBridgeParams) {
    const handleAgentFocusNode = useCallback((nodeId: string) => agentFocusNodeRef.current(nodeId), [agentFocusNodeRef]);

    const changeCanvasView = useCallback(
        (view: CanvasProjectView) => {
            setSearchParams(
                (current) => {
                    const next = new URLSearchParams(current);
                    if (view === "assets") next.set("view", "assets");
                    else next.delete("view");
                    return next;
                },
                { replace: true },
            );
            if (view !== "assets") return;
            // 资产视图覆盖画布，节点浮层和菜单不能悬在它上面。
            setContextMenu(null);
            setDialogNodeId(null);
            setToolbarNodeId(null);
            setHoveredNodeId(null);
        },
        [setContextMenu, setDialogNodeId, setHoveredNodeId, setSearchParams, setToolbarNodeId],
    );

    const locateAssetNode = useCallback(
        (nodeId: string) => {
            changeCanvasView("canvas");
            const selection = new Set([nodeId]);
            selectedNodeIdsRef.current = selection;
            setSelectedNodeIds(selection);
            setSelectedConnectionId(null);
            agentFocusNodeRef.current(nodeId);
        },
        [agentFocusNodeRef, changeCanvasView, selectedNodeIdsRef, setSelectedConnectionId, setSelectedNodeIds],
    );

    const editAssetNode = useCallback(
        (nodeId: string) => {
            locateAssetNode(nodeId);
            setDialogNodeId(nodeId);
        },
        [locateAssetNode, setDialogNodeId],
    );

    const createDramaFromStoryboard = useCallback(
        (node: CanvasNodeData) => {
            const source = canvasStoryboardToDramaSource(node);
            if (!source) {
                message.warning("分镜脚本里还没有可转录的镜头");
                return;
            }
            // 未关联项目的画布在作品创建后关联到新短剧，成为它的精修画布；已关联的画布保持原关联。
            navigate("/projects/new", { state: { prefill: { name: node.title || projectTitle || "画布分镜", sourceFormat: "storyboard", text: source.text, canvasId: domainProjectId ? undefined : projectId } } });
        },
        [domainProjectId, message, navigate, projectId, projectTitle],
    );

    const renameAssetNodes = useCallback(
        (updates: Array<{ nodeId: string; title: string }>) => {
            updates.forEach(({ nodeId, title }) => handleNodeTitleChange(nodeId, title));
        },
        [handleNodeTitleChange],
    );

    const promoteAssetVersion = useCallback(
        (version: CanvasAssetVersion) => {
            const node = nodesRef.current.find((item) => item.id === version.nodeId);
            if (!node) {
                message.info("该节点已删除或尚未同步到画布");
                return;
            }
            if (version.source === "batch") {
                setBatchPrimary(node);
                message.success(`已将${version.label}设为主图`);
                return;
            }
            if (version.mediaVersionId && !adoptNodeMediaVersion(node.id, version.mediaVersionId)) return;
            // 跨节点版本组里，节点内历史版本成为主版本时，承载节点也要成为组内主版本。
            if (node.metadata?.versionOfNodeId && !node.metadata.versionPrimary) setPrimaryVersion(node.id);
        },
        [adoptNodeMediaVersion, message, nodesRef, setBatchPrimary, setPrimaryVersion],
    );

    // Agent 输入框的附件放到画布中心附近（按 3 列网格排开），不改选区、不弹全局进度；上传状态写在节点上。
    const insertAgentFiles = useCallback(
        (files: File[], onError?: (nodeId: string, details: string) => void) => {
            const center = getCanvasCenter();
            const columns = Math.min(files.length, 3);
            return files.map((file, index) => {
                const nodeId = `upload-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
                const position = { x: center.x + ((index % 3) - (columns - 1) / 2) * 380, y: center.y + Math.floor(index / 3) * 300 };
                void createFileNode(file, position, undefined, { quiet: { nodeId, onError: onError ? (details) => onError(nodeId, details) : undefined } });
                return nodeId;
            });
        },
        [createFileNode, getCanvasCenter],
    );

    const insertAgentText = useCallback(
        (text: string, title: string) => {
            const node = { ...createCanvasNode(CanvasNodeType.Text, getCanvasCenter(), { content: text, prompt: text, status: "success" }), title };
            setNodes((current) => [...current, node]);
            return node.id;
        },
        [createCanvasNode, getCanvasCenter, setNodes],
    );

    const insertAgentMarkdown = useCallback(
        (markdown: string, title: string) => {
            const node = { ...createCanvasNode(CanvasNodeType.Text, getCanvasCenter(), { content: markdown, textFormat: "markdown", status: "success" }), title, width: 420, height: 360 };
            setNodes((current) => [...current, node]);
            return node.id;
        },
        [createCanvasNode, getCanvasCenter, setNodes],
    );

    const insertAgentAssets = useCallback(
        async (payloads: InsertAssetPayload[]): Promise<AgentInsertedNode[]> =>
            (await handleAssetsInsert(payloads)).map((node) => ({
                nodeId: node.id,
                title: node.title || "素材",
                kind: node.type === CanvasNodeType.Image ? "image" : node.type === CanvasNodeType.Video ? "video" : node.type === CanvasNodeType.Audio ? "audio" : "text",
                previewUrl: node.type === CanvasNodeType.Image ? node.metadata?.content : undefined,
            })),
        [handleAssetsInsert],
    );

    const insertAgentImageAsset = useCallback(
        async (assetId: string) => {
            const asset = useAssetStore.getState().assets.find((item): item is ImageAsset => item.kind === "image" && item.id === assetId);
            if (!asset) return null;
            return createImageAssetNode(asset, undefined, { quiet: true });
        },
        [createImageAssetNode],
    );

    // 只删除没有连线的节点：用户已经把它接到别的节点上，说明它不再只是这条消息的附件。
    const discardAgentNodes = useCallback(
        (nodeIds: string[]) => {
            const linked = new Set(connectionsRef.current.flatMap((connection) => [connection.fromNodeId, connection.toNodeId]));
            const removable = nodeIds.filter((id) => !linked.has(id) && nodesRef.current.some((node) => node.id === id));
            if (removable.length) deleteNodes(new Set(removable));
        },
        [connectionsRef, deleteNodes, nodesRef],
    );

    return {
        handleAgentFocusNode,
        changeCanvasView,
        locateAssetNode,
        editAssetNode,
        createDramaFromStoryboard,
        renameAssetNodes,
        promoteAssetVersion,
        insertAgentFiles,
        insertAgentText,
        insertAgentMarkdown,
        insertAgentAssets,
        insertAgentImageAsset,
        discardAgentNodes,
    };
}
