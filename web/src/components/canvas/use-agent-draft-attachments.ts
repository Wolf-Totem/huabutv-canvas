import { useEffect, useMemo, useRef, useState, type Dispatch, type DragEvent as ReactDragEvent, type SetStateAction } from "react";
import type { InsertAssetPayload } from "@/components/canvas/asset-picker-modal";
import { CANVAS_IMAGE_ASSET_DND_TYPE } from "@/lib/canvas/canvas-asset-dnd";
import { AGENT_ATTACHMENT_MAX, agentAttachmentFileKey, agentAttachmentStatusKey, checkAgentAttachmentFiles, parseAgentAttachmentStatus, removeAgentNodeReference, replaceAgentPastedText } from "@/lib/canvas/agent-composer-attachments";
import { agentTextLength } from "@/lib/canvas/agent-outbox";
import { canvasNodeMentionToken } from "@/lib/canvas/canvas-resource-references";
import { useAssetStore } from "@/stores/use-asset-store";
import { useGlobalAgentStore, type AgentInsertedNode } from "@/stores/use-global-agent-store";
import { useUserStore } from "@/stores/use-user-store";
import type { CloudAgentChatAttachment } from "./canvas-cloud-agent-attachments";

/**
 * 输入框草稿的附件：都是画布节点；createdHere 表示由这个输入框新建，移除时可一起从画布删除。
 * file 只留在内存里，用于上传失败后重试；sourceText 是长文本转节点前的原文，移除卡片时放回正文。
 */
export type AgentDraftAttachment = {
    nodeId: string;
    name: string;
    url: string;
    objectUrl?: boolean;
    kind: "image" | "text" | "video" | "audio";
    canvasId: string;
    createdHere: boolean;
    fileKey?: string;
    file?: File;
    failure?: string;
    sourceText?: string;
};

/** 来自输入框的消息额外带上的内容：附件节点引用（排在选区前作为重点），以及是否不带选区。 */
export type ComposerExtras = { attachmentNodeIds: string[]; excludeSelection: boolean };

const NOT_ON_CANVAS_REASON = "进入画布后可以添加图片和素材：它们会先放到画布上，再引用给 Agent";

function releaseAttachmentUrls(items: readonly AgentDraftAttachment[]) {
    for (const item of items) if (item.objectUrl) URL.revokeObjectURL(item.url);
}

/**
 * 统一托管 Agent 面板的草稿附件、拖拽接入、选区引用与长文本转节点流程，
 * 与会话流、审批、外发队列解耦，避免主面板文件膨胀。
 */
export function useAgentDraftAttachments({
    canvasId,
    view,
    prompt,
    setPrompt,
    appMessage,
}: {
    canvasId: string;
    view: "chat" | "history" | "settings";
    prompt: string;
    setPrompt: Dispatch<SetStateAction<string>>;
    appMessage: { warning: (content: string) => unknown; info: (content: string) => unknown };
}) {
    const selectionCount = useGlobalAgentStore((state) => (canvasId && state.canvas?.canvasId === canvasId ? state.canvas.selectedNodeIds.length : 0));
    const insertAgentFiles = useGlobalAgentStore((state) => (canvasId && state.canvas?.canvasId === canvasId ? state.canvas.insertAgentFiles : undefined));
    const insertAgentText = useGlobalAgentStore((state) => (canvasId && state.canvas?.canvasId === canvasId ? state.canvas.insertAgentText : undefined));
    const insertAgentAssets = useGlobalAgentStore((state) => (canvasId && state.canvas?.canvasId === canvasId ? state.canvas.insertAgentAssets : undefined));
    const insertAgentImageAsset = useGlobalAgentStore((state) => (canvasId && state.canvas?.canvasId === canvasId ? state.canvas.insertAgentImageAsset : undefined));
    const discardAgentNodes = useGlobalAgentStore((state) => state.canvas?.discardAgentNodes);

    const [draftAttachments, setDraftAttachments] = useState<AgentDraftAttachment[]>([]);
    const draftAttachmentsRef = useRef(draftAttachments);
    draftAttachmentsRef.current = draftAttachments;
    const seenAttachmentNodesRef = useRef(new Set<string>());
    const attachmentIdsCsv = draftAttachments.map((item) => item.nodeId).join(",");
    // 只订阅附件节点的上传状态签名：画布拖动、编辑不会让面板重渲染。
    const attachmentStatusKey = useGlobalAgentStore((state) => agentAttachmentStatusKey(state.canvas?.canvasNodes, attachmentIdsCsv));
    const attachmentStates = useMemo(() => parseAgentAttachmentStatus(attachmentStatusKey), [attachmentStatusKey]);
    const [selectionExcluded, setSelectionExcluded] = useState(false);
    const [longTextOffer, setLongTextOffer] = useState<{ text: string } | null>(null);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [dropActive, setDropActive] = useState(false);
    const dropDepthRef = useRef(0);

    // 消息发出或入队：附件的引用已经写进正文，草稿里的附件、「不带选区」和长文本提示一起清掉。
    const consumeDraftAttachments = () => {
        releaseAttachmentUrls(draftAttachmentsRef.current);
        draftAttachmentsRef.current = [];
        setDraftAttachments([]);
        setSelectionExcluded(false);
        setLongTextOffer(null);
    };

    useEffect(() => {
        attachmentStates.forEach((state, id) => {
            if (state.status !== "pending") seenAttachmentNodesRef.current.add(id);
        });
    }, [attachmentStates]);

    // 离开或切换画布：附件节点留在原画布上，草稿里不再带它们。
    useEffect(() => {
        const stale = draftAttachmentsRef.current.filter((item) => item.canvasId !== canvasId);
        if (stale.length) {
            releaseAttachmentUrls(stale);
            draftAttachmentsRef.current = draftAttachmentsRef.current.filter((item) => item.canvasId === canvasId);
            setDraftAttachments(draftAttachmentsRef.current);
        }
        setSelectionExcluded(false);
        setLongTextOffer(null);
    }, [canvasId]);

    useEffect(() => () => releaseAttachmentUrls(draftAttachmentsRef.current), []);

    const composerAttachments: CloudAgentChatAttachment[] = draftAttachments.map((item) => {
        const state = attachmentStates.get(item.nodeId);
        const seen = seenAttachmentNodesRef.current.has(item.nodeId);
        // 占位节点没建出来就失败（failure），或节点出现过又不见了（被删除）。
        const status = state?.status === "pending" ? (item.failure && !seen ? "error" : seen ? "missing" : "pending") : (state?.status ?? "pending");
        const error = status === "error" ? state?.error || item.failure : undefined;
        const failed = status === "error" || status === "local_only" || status === "missing";
        return { id: item.nodeId, nodeId: item.nodeId, name: item.name, url: item.url, kind: item.kind, status, progress: state?.progress, error, retryable: failed && Boolean(item.file) };
    });

    const readyAttachmentIds = composerAttachments.flatMap((item) => (item.status === "ready" && item.nodeId ? [item.nodeId] : []));
    const attachmentBlockReason = composerAttachments.some((item) => item.status === "uploading" || item.status === "pending")
        ? "图片还在上传，传完再发送"
        : composerAttachments.some((item) => item.status === "error" || item.status === "local_only" || item.status === "missing")
          ? "有附件没传到服务器或已从画布删除，Agent 看不到；移除它再发送"
          : null;
    const currentComposerExtras = (): ComposerExtras => ({ attachmentNodeIds: readyAttachmentIds, excludeSelection: selectionExcluded });

    const appendDraftAttachments = (added: readonly AgentDraftAttachment[]) => {
        if (!added.length) return;
        draftAttachmentsRef.current = [...draftAttachmentsRef.current, ...added];
        setDraftAttachments(draftAttachmentsRef.current);
    };

    const appendInsertedNodes = (nodes: readonly AgentInsertedNode[]) => appendDraftAttachments(nodes.map((node) => ({ nodeId: node.nodeId, name: node.title, url: node.previewUrl || "", kind: node.kind, canvasId, createdHere: true })));

    // 占位节点建出来之前就失败：原因写在卡片上，可以重试或移除。
    const markAttachmentFailure = (nodeId: string, details: string) => {
        if (!draftAttachmentsRef.current.some((item) => item.nodeId === nodeId)) return;
        draftAttachmentsRef.current = draftAttachmentsRef.current.map((item) => (item.nodeId === nodeId ? { ...item, failure: details || "图片读取失败" } : item));
        setDraftAttachments(draftAttachmentsRef.current);
    };

    const addComposerFiles = (input: FileList | File[] | null) => {
        const files = Array.from(input ?? []);
        if (!files.length) return;
        if (!insertAgentFiles) {
            void appMessage.warning(NOT_ON_CANVAS_REASON);
            return;
        }
        const existing = draftAttachmentsRef.current;
        const maxBytes = Math.max(1, useUserStore.getState().runtimeLimits.resourceUploadMB || 50) * 1024 * 1024;
        const check = checkAgentAttachmentFiles(files, { existingCount: existing.length, existingKeys: new Set(existing.flatMap((item) => (item.fileKey ? [item.fileKey] : []))), maxBytes });
        if (check.problems.length) void appMessage.warning(check.problems.join("；"));
        if (!check.accepted.length) return;
        const nodeIds = insertAgentFiles(check.accepted, markAttachmentFailure);
        appendDraftAttachments(
            check.accepted.map((file, index) => ({
                nodeId: nodeIds[index],
                name: file.name || `图片${existing.length + index + 1}`,
                url: URL.createObjectURL(file),
                objectUrl: true,
                kind: "image" as const,
                canvasId,
                createdHere: true,
                fileKey: agentAttachmentFileKey(file),
                file,
            })),
        );
        if (check.hasGif) void appMessage.info("GIF 图片 Agent 只看第一帧");
    };

    // 重试：换一个新节点重新上传同一个文件；失败的旧节点（这次新建、没连线的）从画布删掉，正文里的引用换成新节点。
    const retryDraftAttachment = (nodeId: string) => {
        const target = draftAttachmentsRef.current.find((item) => item.nodeId === nodeId);
        if (!target?.file || !insertAgentFiles || target.canvasId !== canvasId) return;
        const [nextId] = insertAgentFiles([target.file], markAttachmentFailure);
        if (!nextId) return;
        if (target.createdHere) discardAgentNodes?.([nodeId]);
        draftAttachmentsRef.current = draftAttachmentsRef.current.map((item) => (item.nodeId === nodeId ? { ...item, nodeId: nextId, failure: undefined, createdHere: true } : item));
        setDraftAttachments(draftAttachmentsRef.current);
        setPrompt((current) => current.split(canvasNodeMentionToken(nodeId)).join(canvasNodeMentionToken(nextId)));
    };

    const pickAssets = async (payloads: InsertAssetPayload[]) => {
        setAssetPickerOpen(false);
        if (!insertAgentAssets || !payloads.length) return;
        const room = AGENT_ATTACHMENT_MAX - draftAttachmentsRef.current.length;
        if (room <= 0) {
            void appMessage.warning(`每条消息最多 ${AGENT_ATTACHMENT_MAX} 个附件`);
            return;
        }
        if (payloads.length > room) void appMessage.warning(`每条消息最多 ${AGENT_ATTACHMENT_MAX} 个附件，只添加了前 ${room} 个`);
        try {
            appendInsertedNodes(await insertAgentAssets(payloads.slice(0, room)));
        } catch {
            // 画布已经提示了失败原因。
        }
    };

    const addDraggedAsset = async (assetId: string) => {
        if (!insertAgentImageAsset) {
            void appMessage.warning(NOT_ON_CANVAS_REASON);
            return;
        }
        if (draftAttachmentsRef.current.length >= AGENT_ATTACHMENT_MAX) {
            void appMessage.warning(`每条消息最多 ${AGENT_ATTACHMENT_MAX} 个附件`);
            return;
        }
        const asset = useAssetStore.getState().assets.find((item) => item.id === assetId);
        const nodeId = await insertAgentImageAsset(assetId);
        if (!nodeId) {
            void appMessage.warning("素材不存在或已不可用");
            return;
        }
        appendInsertedNodes([{ nodeId, title: asset?.title || "素材图片", kind: "image", previewUrl: asset?.coverUrl }]);
    };

    const removeDraftAttachment = (nodeId: string) => {
        const target = draftAttachmentsRef.current.find((item) => item.nodeId === nodeId);
        if (!target) return;
        releaseAttachmentUrls([target]);
        draftAttachmentsRef.current = draftAttachmentsRef.current.filter((item) => item.nodeId !== nodeId);
        setDraftAttachments(draftAttachmentsRef.current);
        const token = canvasNodeMentionToken(nodeId);
        // 长文本转成的节点：原文放回正文里引用所在的位置，不丢内容。
        setPrompt((current) => (target.sourceText && current.includes(token) ? current.split(token).join(target.sourceText) : removeAgentNodeReference(current, nodeId)));
        // 这次添加时新建、还没连线的节点一起从画布删掉（进撤销栈）。
        if (target.createdHere && target.canvasId === canvasId) discardAgentNodes?.([nodeId]);
    };

    const referenceSelection = () => {
        const liveCanvas = useGlobalAgentStore.getState().canvas;
        if (!canvasId || liveCanvas?.canvasId !== canvasId || !liveCanvas.selectedNodeIds.length) return;
        setPrompt((current) => {
            const tokens = liveCanvas.selectedNodeIds
                .slice(0, 16)
                .map(canvasNodeMentionToken)
                .filter((token) => !current.includes(token));
            if (!tokens.length) return current;
            return current.trim() ? `${current.replace(/\s+$/u, "")} ${tokens.join(" ")} ` : `${tokens.join(" ")} `;
        });
    };

    const longTextVisible = Boolean(longTextOffer && insertAgentText && prompt.replace(/\r\n?/gu, "\n").includes(longTextOffer.text.replace(/\r\n?/gu, "\n").trim().slice(0, 200)));

    const convertLongText = () => {
        const offer = longTextOffer;
        if (!offer || !insertAgentText) return;
        if (draftAttachmentsRef.current.length >= AGENT_ATTACHMENT_MAX) {
            void appMessage.warning(`每条消息最多 ${AGENT_ATTACHMENT_MAX} 个附件`);
            return;
        }
        const title = `粘贴文本（${agentTextLength(offer.text).toLocaleString()} 字）`;
        const nodeId = insertAgentText(offer.text, title);
        const replaced = replaceAgentPastedText(prompt, offer.text, canvasNodeMentionToken(nodeId));
        if (replaced !== null) setPrompt(replaced);
        else void appMessage.info("已放到画布上，发送时会带上这个文本节点；没找到刚才粘贴的原文，请手动删掉");
        appendDraftAttachments([{ nodeId, name: title, url: "", kind: "text", canvasId, createdHere: true, ...(replaced !== null ? { sourceText: offer.text } : {}) }]);
        setLongTextOffer(null);
    };

    // 拖进面板：文件和素材托盘的图片都接住，面板范围内的拖放一律拦下，避免浏览器打开文件。
    const acceptsPanelDrop = (event: ReactDragEvent) => {
        const types = Array.from(event.dataTransfer.types);
        return types.includes("Files") || types.includes(CANVAS_IMAGE_ASSET_DND_TYPE);
    };

    const panelDropHandlers = {
        onDragEnter: (event: ReactDragEvent) => {
            if (!acceptsPanelDrop(event)) return;
            event.preventDefault();
            dropDepthRef.current += 1;
            setDropActive(true);
        },
        onDragOver: (event: ReactDragEvent) => {
            if (!acceptsPanelDrop(event)) return;
            event.preventDefault();
            event.dataTransfer.dropEffect = insertAgentFiles ? "copy" : "none";
        },
        onDragLeave: (event: ReactDragEvent) => {
            if (!acceptsPanelDrop(event)) return;
            dropDepthRef.current = Math.max(0, dropDepthRef.current - 1);
            if (!dropDepthRef.current) setDropActive(false);
        },
        onDrop: (event: ReactDragEvent) => {
            if (!acceptsPanelDrop(event)) return;
            event.preventDefault();
            dropDepthRef.current = 0;
            setDropActive(false);
            if (view !== "chat") return;
            const assetId = event.dataTransfer.getData(CANVAS_IMAGE_ASSET_DND_TYPE);
            if (assetId) {
                void addDraggedAsset(assetId);
                return;
            }
            addComposerFiles(Array.from(event.dataTransfer.files));
        },
    };

    return {
        notOnCanvasReason: NOT_ON_CANVAS_REASON,
        selectionCount,
        insertAgentFiles,
        insertAgentText,
        insertAgentAssets,
        selectionExcluded,
        setSelectionExcluded,
        longTextOffer,
        setLongTextOffer,
        longTextVisible,
        convertLongText,
        assetPickerOpen,
        setAssetPickerOpen,
        dropActive,
        panelDropHandlers,
        composerAttachments,
        readyAttachmentIds,
        attachmentBlockReason,
        currentComposerExtras,
        consumeDraftAttachments,
        addComposerFiles,
        retryDraftAttachment,
        pickAssets,
        removeDraftAttachment,
        referenceSelection,
    };
}
