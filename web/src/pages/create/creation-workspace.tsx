import { ImageSizePicker } from "@/components/image-size-picker";
import { workspaceTeamId } from "@/lib/workspace-routes";
import { imageResolutionUsesQuality, imageSizePresets } from "@/lib/image-size-presets";
import { createPortal } from "react-dom";
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type PointerEvent, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ShadcnButton, ShadcnPopover, ShadcnPopoverContent, ShadcnPopoverTrigger, ShadcnSpinner } from "@/components/ui/shadcn";
import { useWorkspaceTopBarMount } from "@/components/layout/workspace-top-bar-extension";
import { Tooltip } from "@/components/ui/base/tooltip";
import { Reorder, LayoutGroup, motion, useReducedMotion } from "motion/react";
import { type ThinkingLevel, type ThinkingRequest } from "@/lib/text-thinking";
import { ThinkingLevelSlider } from "@/components/thinking-level-slider";
import {
    ArrowLeftRight,
    ArrowUp,
    Check,
    ChevronDown,
    ChevronLeft,
    ChevronRight,
    Clapperboard,
    Clock3,
    Film,
    History,
    Image as ImageIcon,
    LoaderCircle,
    Maximize2,
    MessageSquareText,
    Minimize2,
    Music2,
    Plus,
    SlidersHorizontal,
    Sparkles,
    Trash2,
    Waves,
    X,
    Orbit,
    PenLine,
} from "lucide-react";

import { WorkingGlow } from "@/components/ai/working-indicator";
import { formatVideoResolutionLabel as videoResolutionLabel } from "@/lib/video-generation-options";
import { CanvasResourceMentionTextarea } from "@/components/canvas/canvas-resource-mention-textarea";
import { VoiceRecordingButton } from "@/components/conversation/voice-recording-button";
import { SpotlightSurface } from "@/components/ui/aceternity/spotlight-surface";
import { ModelPicker } from "@/components/model-picker";
import { aceternityMotion } from "@/lib/aceternity-motion";
import { CreditSymbol, requestCreditCost } from "@/constant/credits";
import { ASSET_CATEGORY_LABELS } from "@/lib/asset-category";
import { formatShotOrdinal } from "@/lib/shot-label";
import { buildImageResolutionOptions, formatImageResolutionSize, supportsImageResolutionPresets } from "@/lib/image-resolution-tiers";
import { videoDurationOptions, type ImageCapabilityConfig, type VideoCapabilityConfig } from "@/lib/model-capabilities";
import { preserveVideoSettings as normalizeVideoValue } from "@/lib/media-settings";
import { mediaSettingIssues } from "@/lib/media-settings";
import { MediaSettingsNotice } from "@/components/media-settings-notice";
import { mergedImageCapabilityConfig, type ModelRequirements } from "@/lib/model-selection";
import { imageQualityLabel } from "@/lib/image-quality";
import { modelQuoteDescription, modelQuoteRequest } from "@/lib/model-pricing";
import { quoteModel, type LogicalModelQuote } from "@/services/api/logical-models";
import { modelOptionName, resolveModelChannel, type AiConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { useGenerationBatchLimit, batchQuoteTotal } from "@/lib/generation-batch-limit";
import type { PromptOptimizerProvider } from "@/lib/plugins/plugin-types";
import {
    audioFormatLabelForConfig,
    audioFormatOptionsForConfig,
    audioProtocolProfileForConfig,
    audioSpeedLabel,
    audioVoiceLabelForConfig,
    audioVoiceOptionsForConfig,
    musicStylePresets,
    normalizeAudioFormatForConfig,
    normalizeAudioSpeedForConfig,
    normalizeAudioVoiceForConfig,
    resolveAudioModeForConfig,
} from "@/lib/audio-generation";
import type { VideoGenerationModeOption } from "@/lib/video-generation-mode";
import { type CreationReference } from "./creation-references";
import { hasCreationReferenceDrop, readCreationReferenceDrop, type CreationReferenceDrop } from "./creation-reference-drop";
import { creationAttachmentKind, type CreationAttachment, type CreationMode } from "./creation-assets";
import { countOptions, modeLabels, qualityOptions, resolutionOptions, type CreationShotRailEntry } from "./creation-types";
import { creationMessageNeedsResultSync } from "./creation-conversations";
import "./creation-product.css";
import "./creation-scrollbars.css";
import { CreationAttachmentThumbnail, CreationMediaPreviewModal } from "./creation-workspace-messages";

export { CreationHistoryDrawer } from "./creation-workspace-history";
export { CreationMessageView } from "./creation-workspace-messages";
export { CreationEmptyBanner, CreationEmptySuggest, CreationFeaturedWorks } from "./creation-workspace-empty";

const CanvasPromptOptimizerDrawer = lazy(() => import("@/components/canvas/canvas-prompt-optimizer-drawer").then((module) => ({ default: module.CanvasPromptOptimizerDrawer })));
const ImageParameterFields = lazy(() => import("@/components/image-parameter-fields").then((module) => ({ default: module.ImageParameterFields })));
const LegacyAntdScope = lazy(() => import("@/components/layout/legacy-antd-scope").then((module) => ({ default: module.LegacyAntdScope })));

export const creationAssetCategoryLabels: Record<string, string> = { all: "全部素材", ...ASSET_CATEGORY_LABELS };

export function CreationWorkspaceToolbar({
    shots,
    onJumpToShot,
    onNewConversation,
    onOpenHistory,
    onContinueCanvas,
    openingCanvas,
}: {
    shots: CreationShotRailEntry[];
    onJumpToShot: (shot: CreationShotRailEntry) => void;
    onNewConversation: () => void;
    onOpenHistory: () => void;
    onContinueCanvas: () => void;
    openingCanvas: boolean;
}) {
    const [railOpen, setRailOpen] = useState(false);
    const railRef = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!railOpen) return;
        const onPointerDown = (event: MouseEvent) => {
            if (railRef.current && !railRef.current.contains(event.target as Node)) setRailOpen(false);
        };
        window.addEventListener("mousedown", onPointerDown);
        return () => window.removeEventListener("mousedown", onPointerDown);
    }, [railOpen]);
    const mount = useWorkspaceTopBarMount();
    const toolbar = (
        <header className="creation-thread-toolbar">
            <div className="creation-toolbar-shots" ref={railRef}>
                <button type="button" className="creation-rail-trigger" aria-expanded={railOpen} aria-haspopup="listbox" onClick={() => setRailOpen((open) => !open)}>
                    <Clapperboard />
                    镜头时间线{shots.length > 0 ? <em className="creation-rail-count">{shots.length}</em> : null}
                </button>
                {railOpen ? (
                    <div className="creation-rail-pop" role="listbox" aria-label="镜头时间线">
                        <div className="creation-rail-pop-head">
                            <span className="creation-rail-pop-title">
                                镜头时间线<small>{shots.length ? `共 ${shots.length} 镜` : "空轨道"}</small>
                            </span>
                            <button type="button" className="creation-rail-pop-close" aria-label="关闭镜头列表" onClick={() => setRailOpen(false)}>
                                <X />
                            </button>
                        </div>
                        {shots.length ? (
                            <ol className="creation-rail-list">
                                {shots.map((shot) => {
                                    const resultStatus = shot.result?.status;
                                    const resultNeedsSync = Boolean(shot.result && creationMessageNeedsResultSync(shot.result));
                                    const statusLabel = resultStatus === "done" ? "完成" : resultNeedsSync ? "待同步" : resultStatus === "error" ? "生成失败" : resultStatus === "pending" ? "生成中" : resultStatus === "cancelled" ? "已停止" : "待生成";
                                    return (
                                        <li key={shot.key}>
                                            <button
                                                type="button"
                                                role="option"
                                                aria-selected="false"
                                                className="creation-rail-row"
                                                onClick={() => {
                                                    setRailOpen(false);
                                                    onJumpToShot(shot);
                                                }}
                                            >
                                                <span className="creation-rail-row-shot">{formatShotOrdinal(shot.ordinal - 1)}</span>
                                                <span className="creation-rail-row-prompt">{shot.user.content || "视频镜头"}</span>
                                                <span className={`creation-rail-row-state is-${resultNeedsSync ? "sync" : resultStatus || "idle"}`}>{statusLabel}</span>
                                            </button>
                                        </li>
                                    );
                                })}
                            </ol>
                        ) : (
                            <p className="creation-rail-empty">在下方发送一条视频消息，就会自动成为第 1 镜。</p>
                        )}
                    </div>
                ) : null}
            </div>
            <div className="creation-toolbar-actions">
                <ShadcnButton size="sm" loading={openingCanvas} onClick={onContinueCanvas}>
                    画布中继续
                </ShadcnButton>
                <Tooltip title="新建创作">
                    <button type="button" aria-label="新建创作" className="creation-toolbar-action" onClick={onNewConversation}>
                        <Plus />
                    </button>
                </Tooltip>
                <Tooltip title="历史对话">
                    <button type="button" aria-label="查看历史对话" className="creation-toolbar-action" onClick={onOpenHistory}>
                        <History />
                    </button>
                </Tooltip>
            </div>
        </header>
    );
    if (mount) return createPortal(toolbar, mount);
    if (mount === null) return null;
    return toolbar;
}

type ComposerProps = {
    variant: "empty" | "thread";
    mode: CreationMode;
    prompt: string;
    setPrompt: (value: string) => void;
    busy: boolean;
    generationActive: boolean;
    referenceReplacementBusy: boolean;
    referenceDropBusy: boolean;
    onReferenceDrop: (drop: CreationReferenceDrop) => void;
    attachments: CreationAttachment[];
    referenceImageSize?: { width: number; height: number };
    maxReferences: number;
    references: CreationReference[];
    onRemoveAttachment: (id: string) => void;
    onClearAttachments: () => void;
    onClearComposer: () => void;
    onReorderAttachments: (attachments: CreationAttachment[]) => void;
    onReplaceAttachment: (targetAttachmentId: string, replacement: CreationAttachment) => void;
    onReplaceReferenceFiles: (targetAttachmentId: string, files: File[]) => void;
    onOpenLibrary: () => void;
    onModeChange: (mode: CreationMode) => void;
    model: string;
    modelRequirements: ModelRequirements;
    videoProfile: VideoCapabilityConfig;
    imageProfile: ImageCapabilityConfig;
    config: AiConfig;
    onModelChange: (value: string) => void;
    ratio: string;
    setRatio: (value: string) => void;
    seconds: string;
    setSeconds: (value: string) => void;
    quality: string;
    setQuality: (value: string) => void;
    imageResolution: string;
    setImageResolution: (value: string) => void;
    imageParameters?: string;
    setImageParameters: (value: string) => void;
    setTransparentBackground: (value: string) => void;
    videoQuality: string;
    setVideoQuality: (value: string) => void;
    videoMode?: string;
    setVideoMode?: (value: string) => void;
    videoModeOptions?: VideoGenerationModeOption[];
    onSwapVideoFrames?: () => void;
    audioMode?: string;
    setAudioMode?: (value: string) => void;
    audioFormat?: string;
    setAudioFormat?: (value: string) => void;
    audioVoice?: string;
    setAudioVoice?: (value: string) => void;
    audioSpeed?: string;
    setAudioSpeed?: (value: string) => void;
    audioInstructions?: string;
    setAudioInstructions?: (value: string) => void;
    count: string;
    setCount: (value: string) => void;
    textStreaming: boolean;
    setTextStreaming: (value: boolean) => void;
    /** 当前模型可选的思考档位；为空时不显示思考控件。 */
    textThinkingLevels: ThinkingLevel[];
    /** 当前生效档位；空字符串表示跟随模型默认且模型没有声明默认值。 */
    textThinkingLevel: ThinkingLevel | "";
    textThinkingRequest: ThinkingRequest;
    setTextThinkingLevel: (value: ThinkingRequest) => void;
    promptOptimizerProvider: PromptOptimizerProvider | null;
    composerFocusRef: RefObject<HTMLTextAreaElement | null>;
    onPromptFocus: () => void;
    placeholderOverride?: string;
    onSubmit: () => void;
};

type CreationReferenceFilter = "all" | "image" | "video" | "audio" | "file";

const CREATION_PROMPT_MIN_HEIGHT = 48;
const CREATION_PROMPT_MAX_HEIGHT = 300;

function clampCreationPromptHeight(height: number) {
    return Math.min(CREATION_PROMPT_MAX_HEIGHT, Math.max(CREATION_PROMPT_MIN_HEIGHT, Math.ceil(height)));
}

export function CreationComposer(props: ComposerProps) {
    const { t } = useTranslation();
    const [referenceDragOver, setReferenceDragOver] = useState(false);
    const [previewUrl, setPreviewUrl] = useState("");
    const [previewStorageKey, setPreviewStorageKey] = useState<string | undefined>(undefined);
    const [previewType, setPreviewType] = useState<"image" | "video">("image");
    const [promptOptimizerOpen, setPromptOptimizerOpen] = useState(false);
    const [promptHeight, setPromptHeight] = useState(CREATION_PROMPT_MIN_HEIGHT);
    const [referenceFilter, setReferenceFilter] = useState<CreationReferenceFilter>("all");
    const [canDragReferences, setCanDragReferences] = useState(false);
    const [dropTargetReferenceId, setDropTargetReferenceId] = useState<string | null>(null);
    const attachmentTrackRef = useRef<HTMLUListElement>(null);
    const cardDragRef = useRef<{ startX: number; startY: number; moved: boolean } | null>(null);
    const suppressAttachmentClickRef = useRef(false);
    const [trackState, setTrackState] = useState({ canScrollLeft: false, canScrollRight: false, isExpanded: true, isDragging: false });
    const previousAttachmentCountRef = useRef(0);
    const interactionBusy = props.busy || props.referenceReplacementBusy || props.referenceDropBusy;
    // 创作页张数等于拆单数，上限按账号同时任务数，硬上限仍为 15。
    const imageBatchLimit = Math.min(15, useGenerationBatchLimit());
    const settingsError = mediaSettingIssues(props.config, props.mode, props.model)
        .map((item) => item.message)
        .join("；");
    const canSubmit = Boolean(props.prompt.trim()) && !interactionBusy && !settingsError;
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
    const userId = useUserStore((state) => state.user?.id);
    const priceChannel = resolveModelChannel(props.config, props.model);
    // 实际提交单数与 index.tsx 的 taskCount 同样 clamp。
    const imageTaskCount = Math.max(1, Math.min(imageBatchLimit, Math.floor(Number(props.count)) || 1));
    // 服务端按单任务报价，图片按每单 1 张询价，显示时再乘实际单数。
    const quoteRequirements = useMemo(() => (props.mode === "image" ? { ...props.modelRequirements, options: { ...props.modelRequirements.options, count: 1 } } : props.modelRequirements), [props.mode, props.modelRequirements]);
    const quoteRequest = useMemo(() => modelQuoteRequest(props.config, props.model, props.mode, quoteRequirements), [props.config, props.mode, props.model, quoteRequirements]);
    const [routeQuote, setRouteQuote] = useState<LogicalModelQuote | null>(null);
    const canOptimizePrompt = Boolean(props.promptOptimizerProvider) && (props.mode === "image" || props.mode === "video");
    const optimizerReferences = props.references.filter((reference) => reference.active && reference.kind !== "skill");
    const credits = requestCreditCost({
        channelMode: priceChannel.scope === "system" ? "remote" : "local",
        modelCosts: priceChannel.modelCosts,
        model: modelOptionName(props.model),
        count: props.mode === "image" ? imageTaskCount : 1,
        seconds: props.mode === "video" ? props.seconds : 1,
        capability: props.mode,
        config: props.config,
        requirements: props.modelRequirements,
    });
    useEffect(() => {
        if (!userId || !creditsEnabled || !quoteRequest) {
            setRouteQuote(null);
            return;
        }
        const controller = new AbortController();
        setRouteQuote(null);
        quoteModel(quoteRequest, controller.signal)
            .then(({ quote }) => setRouteQuote(quote))
            .catch(() => {
                if (!controller.signal.aborted) setRouteQuote(null);
            });
        return () => controller.abort();
    }, [creditsEnabled, quoteRequest, userId]);
    const generationCredits = routeQuote ? batchQuoteTotal(routeQuote.amountMicrocredits, props.mode === "image" ? imageTaskCount : 1) : credits;
    const showCost = creditsEnabled && generationCredits !== null && generationCredits !== undefined;
    const formattedCredits = generationCredits?.toLocaleString("zh-CN", { maximumFractionDigits: 6 });
    const actionLabel = props.referenceReplacementBusy ? "正在替换参考图" : interactionBusy || (props.generationActive && !canSubmit) ? "生成中" : showCost ? `${!userId || routeQuote?.estimated ? "预估" : "消耗"} ${formattedCredits} 积分，发送` : "发送";
    // Send-button working state must span the WHOLE generation (not just the
    // submit-lock window): spinner + glow stay while a message is pending and
    // the composer is empty; typing a next prompt returns the arrow so the
    // user knows a new send is possible.
    const showWorkingSpinner = interactionBusy || (props.generationActive && !canSubmit);
    const showWorkingGlow = props.generationActive && !canSubmit;
    const videoModeOptions = useMemo(() => props.videoModeOptions ?? [], [props.videoModeOptions]);
    const activeVideoModeOption = useMemo(() => videoModeOptions.find((item) => item.operation === props.videoMode) || videoModeOptions[0], [props.videoMode, videoModeOptions]);
    const videoSingleFrame = props.videoProfile.modeLimits?.image_to_video?.maxImages === 1;
    const isVideoFramesMode = props.mode === "video" && Boolean(activeVideoModeOption?.usesFrames);
    const isVideoTextOnlyMode = props.mode === "video" && Boolean(activeVideoModeOption?.textOnly);
    const frameImages = useMemo(() => props.attachments.filter((item) => creationAttachmentKind(item) === "image"), [props.attachments]);
    const audioReferenceCount = useMemo(() => props.attachments.filter((item) => creationAttachmentKind(item) === "audio").length, [props.attachments]);
    const audioProfile = useMemo(() => (props.mode === "audio" ? audioProtocolProfileForConfig(props.config) : null), [props.config, props.mode]);
    const effectiveAudioMode = useMemo(() => (props.mode === "audio" ? resolveAudioModeForConfig(props.config, props.audioMode, audioReferenceCount) : "music"), [audioReferenceCount, props.audioMode, props.config, props.mode]);
    const audioPlaceholder =
        audioProfile?.protocol === "openai-audio" || audioProfile?.protocol === "minimax-speech"
            ? "输入要合成朗读的台词或旁白文本，可在下方选择音色与语速"
            : audioProfile?.protocol === "doubao-streaming-tts"
              ? "写清语气和要说的台词；上传参考音频可用 @Audio1 引用，或传 1 张参考图"
              : audioProfile?.protocol === "volcengine-ark-audio"
                ? "输入要合成的台词与语气描述，可上传最多 3 段参考音频复刻音色"
                : effectiveAudioMode === "tts"
                  ? "输入要朗读的台词或旁白文本，可在下方调整音色、格式与语速"
                  : effectiveAudioMode === "unified_edit"
                    ? "上传参考音频并输入台词，系统将参考音频音色为你配音"
                    : "描述想要的音乐风格、情绪、乐器、节奏或歌词，也可用于人声配音";
    const placeholder =
        props.mode === "text"
            ? "描述你的故事、角色或想继续讨论的创意"
            : props.mode === "image"
              ? "描述画面、人物、场景、构图与风格"
              : props.mode === "audio"
                ? audioPlaceholder
                : isVideoFramesMode
                  ? "描述首帧到尾帧之间的镜头运动、画面过渡与光影节奏"
                  : isVideoTextOnlyMode
                    ? "纯文字描述镜头主体、动作、运镜与光影氛围"
                    : "描述镜头内容，可上传或 @引用图片、视频、音频进行全能参考";
    const emptyPlaceholder =
        props.mode === "audio"
            ? audioProfile?.protocol
                ? audioPlaceholder
                : "描述你想创作的音乐风格、情绪、乐器或歌词，例如：温暖治愈的电影感钢琴与弦乐配乐"
            : isVideoFramesMode
              ? "上传首尾帧图片，描述两帧之间的镜头运动与画面演变"
              : isVideoTextOnlyMode
                ? "直接用文字描述想生成的视频画面、动作、运镜与氛围"
                : "输入你的镜头、画面或故事。也可以添加参考图开始创作";
    const imageReferencesSupported = props.imageProfile.references.maxImages > 0;
    const referencesSupported = props.mode === "image" ? imageReferencesSupported : props.mode === "video" ? !isVideoTextOnlyMode && props.maxReferences > 0 : props.mode === "audio" ? props.maxReferences > 0 : true;
    const canAddMoreReferences = referencesSupported && props.attachments.length < props.maxReferences;
    const addReferenceLabel = interactionBusy
        ? props.referenceReplacementBusy
            ? "正在替换参考图"
            : "生成中暂不能添加参考内容"
        : canAddMoreReferences
          ? props.mode === "audio" && audioProfile?.referenceHint
              ? audioProfile.referenceHint
              : "添加更多参考内容"
          : `已达到当前模型的参考内容上限（${props.maxReferences} 个）`;
    const handlePromptContentSizeChange = useCallback((naturalHeight: number) => {
        const nextHeight = clampCreationPromptHeight(naturalHeight);
        setPromptHeight((currentHeight) => (currentHeight === nextHeight ? currentHeight : nextHeight));
    }, []);
    const referenceCounts = useMemo(
        () =>
            props.attachments.reduce(
                (counts, attachment) => {
                    const kind = creationAttachmentKind(attachment);
                    counts[kind] += 1;
                    return counts;
                },
                { image: 0, video: 0, audio: 0, file: 0 },
            ),
        [props.attachments],
    );
    const visibleAttachments = useMemo(() => (referenceFilter === "all" ? props.attachments : props.attachments.filter((attachment) => creationAttachmentKind(attachment) === referenceFilter)), [props.attachments, referenceFilter]);
    const imageSettingsSupported = props.imageProfile.size.parameter !== "none" || props.imageProfile.quality.supported || imageBatchLimit > 1;
    const updateTrackScrollState = useCallback(() => {
        const track = attachmentTrackRef.current;
        if (!track) return;
        setTrackState((current) => ({
            ...current,
            canScrollLeft: track.scrollLeft > 1,
            canScrollRight: track.scrollLeft + track.clientWidth < track.scrollWidth - 1,
        }));
    }, []);
    const setReferencePanelExpanded = useCallback((isExpanded: boolean) => {
        setTrackState((current) => ({ ...current, isExpanded }));
        if (!isExpanded) setReferenceFilter("all");
    }, []);
    useEffect(() => {
        const hadAttachments = previousAttachmentCountRef.current > 0;
        if (!props.attachments.length) setReferencePanelExpanded(false);
        else if (!hadAttachments) setReferencePanelExpanded(true);
        previousAttachmentCountRef.current = props.attachments.length;
        updateTrackScrollState();
    }, [props.attachments.length, setReferencePanelExpanded, updateTrackScrollState]);
    useEffect(() => {
        const query = window.matchMedia("(hover: hover) and (pointer: fine)");
        const update = () => setCanDragReferences(query.matches);
        update();
        query.addEventListener("change", update);
        return () => query.removeEventListener("change", update);
    }, []);
    useEffect(() => {
        const frame = window.requestAnimationFrame(updateTrackScrollState);
        return () => window.cancelAnimationFrame(frame);
    }, [referenceFilter, trackState.isExpanded, updateTrackScrollState, visibleAttachments.length]);
    const beginCardDrag = (event: PointerEvent<HTMLElement>) => {
        if (event.button !== 0 || interactionBusy || !trackState.isExpanded) return;
        if ((event.target as HTMLElement).closest(".creation-reference-card-remove")) return;
        cardDragRef.current = { startX: event.clientX, startY: event.clientY, moved: false };
    };
    const endCardDrag = (event: PointerEvent<HTMLElement>) => {
        const drag = cardDragRef.current;
        if (!drag) return;
        cardDragRef.current = null;
        if (drag.moved) {
            suppressAttachmentClickRef.current = true;
            window.setTimeout(() => {
                suppressAttachmentClickRef.current = false;
            }, 0);
        }
        if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
        setTrackState((current) => ({ ...current, isDragging: false }));
    };
    const moveCardDrag = (event: PointerEvent<HTMLElement>) => {
        const drag = cardDragRef.current;
        if (!drag || drag.moved) return;
        if (Math.hypot(event.clientX - drag.startX, event.clientY - drag.startY) <= 4) return;
        drag.moved = true;
        setTrackState((current) => ({ ...current, isDragging: true, isExpanded: true }));
    };
    const previewAttachment = (type: "image" | "video", url: string, storageKey?: string) => {
        if (suppressAttachmentClickRef.current || cardDragRef.current?.moved) return;
        setPreviewType(type);
        setPreviewStorageKey(storageKey);
        setPreviewUrl(url);
    };
    const reorderVisibleAttachments = useCallback(
        (next: CreationAttachment[]) => {
            if (referenceFilter === "all") {
                props.onReorderAttachments(next);
                return;
            }
            const visibleIds = new Set(visibleAttachments.map((attachment) => attachment.id));
            const reordered = [...next];
            props.onReorderAttachments(props.attachments.map((attachment) => (visibleIds.has(attachment.id) ? reordered.shift() || attachment : attachment)));
        },
        [props.attachments, props.onReorderAttachments, referenceFilter, visibleAttachments],
    );
    useEffect(() => {
        if (!canOptimizePrompt) setPromptOptimizerOpen(false);
    }, [canOptimizePrompt]);

    const scrollAttachmentTrack = (direction: -1 | 1) => {
        const track = attachmentTrackRef.current;
        if (!track) return;
        track.scrollBy({ left: direction * Math.max(track.clientWidth * 0.72, 120), behavior: "smooth" });
        window.setTimeout(updateTrackScrollState, 180);
    };
    const imageReferenceAtPoint = (x: number, y: number) => {
        for (const element of document.elementsFromPoint(x, y)) {
            const chip = element.closest<HTMLElement>("[data-mention-reference-id]");
            const referenceId = chip?.dataset.mentionReferenceId;
            const reference = referenceId ? props.references.find((item) => item.id === referenceId) : undefined;
            if (reference?.kind === "image" && reference.attachmentId) return reference;
        }
        return undefined;
    };
    // 首页空态嵌在 CreationModeCard 里：外框、投影和悬停描边由卡片统一提供。指针高光也关掉，
    // 否则高光停在页签下沿，会把选中页签和内容面切成两块。
    const embedded = props.variant === "empty";
    const clearButton =
        props.prompt.trim() || props.attachments.length || props.references.some((reference) => reference.active) ? (
            <Tooltip title="清空提示词和参考内容">
                <button type="button" className="creation-chat-control is-clear" onClick={props.onClearComposer} disabled={interactionBusy} aria-label="清空提示词和参考内容">
                    <Trash2 />
                    <span>清空</span>
                </button>
            </Tooltip>
        ) : null;
    const surface = (
        <SpotlightSurface
            className={`creation-chat-composer is-${props.variant}${referenceDragOver ? " is-reference-drag-over" : ""}`}
            contentClassName="contents"
            spotlightColor={embedded ? "transparent" : "color-mix(in srgb, var(--user-ink) 12%, transparent)"}
            spotlightRadius={280}
            onDragOver={(event) => {
                if (!hasCreationReferenceDrop(event.dataTransfer)) return;
                if (event.defaultPrevented) {
                    setReferenceDragOver(false);
                    return;
                }
                event.preventDefault();
                event.dataTransfer.dropEffect = interactionBusy ? "none" : "copy";
                setReferenceDragOver(!interactionBusy);
            }}
            onDragLeave={(event) => {
                if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) setReferenceDragOver(false);
            }}
            onDrop={(event) => {
                setReferenceDragOver(false);
                // 引用标签已处理的文件替换不能再追加一遍。
                if (event.defaultPrevented || !hasCreationReferenceDrop(event.dataTransfer)) return;
                event.preventDefault();
                event.stopPropagation();
                if (interactionBusy) return;
                const drop = readCreationReferenceDrop(event.dataTransfer);
                if (drop) props.onReferenceDrop(drop);
            }}
        >
            {referenceDragOver || props.referenceDropBusy ? (
                <div className="creation-reference-drop-hint" role="status">
                    {props.referenceDropBusy ? "正在添加参考图…" : "松开添加参考图"}
                </div>
            ) : null}
            <div className="creation-chat-writing-surface">
                <div className={props.variant === "empty" && referencesSupported && !props.attachments.length && !isVideoFramesMode ? "creation-chat-editor is-jm-with-drop" : "creation-chat-editor"}>
                    {isVideoFramesMode ? (
                        <div className="mb-2.5 flex flex-wrap items-center gap-2" role="group" aria-label="首尾帧图片设置">
                            <div className="flex items-center gap-2">
                                <button
                                    type="button"
                                    className="group relative flex h-14 w-24 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-dashed border-[var(--jm-border-strong)] bg-[var(--jm-surface-elevated)] text-xs text-[var(--user-ink-muted)] transition hover:border-[var(--jm-accent-border)] hover:text-[var(--user-ink)] cursor-pointer"
                                    onClick={props.onOpenLibrary}
                                    disabled={interactionBusy}
                                >
                                    {frameImages[0] ? (
                                        <>
                                            <img src={frameImages[0].previewUrl || ("dataUrl" in frameImages[0] ? frameImages[0].dataUrl : frameImages[0].url)} alt="首帧" className="size-full object-cover" />
                                            <span className="absolute bottom-1 left-1 rounded bg-black/75 px-1.5 py-0.5 text-[10px] font-medium text-white">首帧</span>
                                            <span
                                                role="button"
                                                tabIndex={0}
                                                aria-label="移除首帧"
                                                className="absolute right-1 top-1 grid size-4 place-items-center rounded-full bg-black/75 text-white opacity-0 transition group-hover:opacity-100"
                                                onClick={(event) => {
                                                    event.stopPropagation();
                                                    props.onRemoveAttachment(frameImages[0].id);
                                                }}
                                            >
                                                <X className="size-2.5" />
                                            </span>
                                        </>
                                    ) : (
                                        <span className="flex flex-col items-center gap-0.5">
                                            <Plus className="size-3.5" />
                                            <span>首帧图</span>
                                        </span>
                                    )}
                                </button>
                                {!videoSingleFrame ? (
                                    <>
                                        <Tooltip title="互换首尾帧">
                                            <button
                                                type="button"
                                                className="grid size-7 shrink-0 place-items-center rounded-full border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink-muted)] transition hover:text-[var(--user-ink)] disabled:opacity-35 cursor-pointer"
                                                disabled={interactionBusy || frameImages.length < 2}
                                                onClick={props.onSwapVideoFrames}
                                                aria-label="互换首尾帧"
                                            >
                                                <ArrowLeftRight className="size-3.5" />
                                            </button>
                                        </Tooltip>
                                        <button
                                            type="button"
                                            className="group relative flex h-14 w-24 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-dashed border-[var(--jm-border-strong)] bg-[var(--jm-surface-elevated)] text-xs text-[var(--user-ink-muted)] transition hover:border-[var(--jm-accent-border)] hover:text-[var(--user-ink)] cursor-pointer"
                                            onClick={props.onOpenLibrary}
                                            disabled={interactionBusy}
                                        >
                                            {frameImages[1] ? (
                                                <>
                                                    <img src={frameImages[1].previewUrl || ("dataUrl" in frameImages[1] ? frameImages[1].dataUrl : frameImages[1].url)} alt="尾帧" className="size-full object-cover" />
                                                    <span className="absolute bottom-1 left-1 rounded bg-black/75 px-1.5 py-0.5 text-[10px] font-medium text-white">尾帧</span>
                                                    <span
                                                        role="button"
                                                        tabIndex={0}
                                                        aria-label="移除尾帧"
                                                        className="absolute right-1 top-1 grid size-4 place-items-center rounded-full bg-black/75 text-white opacity-0 transition group-hover:opacity-100"
                                                        onClick={(event) => {
                                                            event.stopPropagation();
                                                            props.onRemoveAttachment(frameImages[1].id);
                                                        }}
                                                    >
                                                        <X className="size-2.5" />
                                                    </span>
                                                </>
                                            ) : (
                                                <span className="flex flex-col items-center gap-0.5">
                                                    <Plus className="size-3.5" />
                                                    <span>尾帧(可选)</span>
                                                </span>
                                            )}
                                        </button>
                                    </>
                                ) : null}
                            </div>
                            <span className="text-xs text-[var(--user-ink-soft)]">{videoSingleFrame ? "当前模型支持单首帧图生视频" : "已选首尾帧将按顺序精准控制画面起止"}</span>
                        </div>
                    ) : null}
                    {props.variant === "empty" && referencesSupported && !props.attachments.length && !isVideoFramesMode ? (
                        <Tooltip title={addReferenceLabel}>
                            <button type="button" className="jm-inline-drop-tile" onClick={props.onOpenLibrary} disabled={interactionBusy || !canAddMoreReferences} aria-label={addReferenceLabel}>
                                <Plus className="size-5" aria-hidden="true" />
                            </button>
                        </Tooltip>
                    ) : null}
                    <div className="creation-chat-editor-input" style={props.variant === "empty" ? { height: promptHeight } : undefined}>
                        <CanvasResourceMentionTextarea
                            ref={props.composerFocusRef}
                            value={props.prompt}
                            references={props.references}
                            mentionMenuWidth={400}
                            mentionMenuLabels={{ connected: t("create.references.currentTitle") }}
                            sendOnEnter
                            onFocus={props.onPromptFocus}
                            onChange={props.setPrompt}
                            onSubmit={props.onSubmit}
                            onContentSizeChange={props.variant === "empty" ? handlePromptContentSizeChange : undefined}
                            containerClassName={`creation-chat-mention-container${props.variant === "empty" ? " h-full" : ""}`}
                            className="creation-chat-mention-editor creation-scrollbar"
                            style={{ color: "var(--creation-text)" }}
                            placeholder={props.placeholderOverride || (props.variant === "empty" ? emptyPlaceholder : placeholder)}
                            aria-label="创作提示词，可使用 @ 引用当前参考内容或技能；回车发送，Shift+回车换行"
                            spellCheck
                            disabled={interactionBusy}
                            activeDropReferenceId={dropTargetReferenceId}
                            onReferenceFilesDrop={(reference, files) => {
                                const target = props.references.find((item) => item.id === reference.id);
                                if (target?.attachmentId) props.onReplaceReferenceFiles(target.attachmentId, files);
                            }}
                        />
                    </div>
                    {props.attachments.length ? (
                        <div className={`creation-reference-panel${trackState.isExpanded ? " is-expanded" : ""}`} aria-busy={interactionBusy}>
                            {trackState.isExpanded ? (
                                <div className="creation-reference-panel-header">
                                    <div className="creation-reference-filter-tabs" role="group" aria-label="筛选参考内容">
                                        {(
                                            [
                                                { id: "all", label: "全部", count: props.attachments.length },
                                                { id: "image", label: "图片", count: referenceCounts.image },
                                                { id: "video", label: "视频", count: referenceCounts.video },
                                                { id: "audio", label: "音频", count: referenceCounts.audio },
                                                { id: "file", label: "文件", count: referenceCounts.file },
                                            ] as const
                                        ).map((filter) => (
                                            <button key={filter.id} type="button" aria-pressed={referenceFilter === filter.id} className={referenceFilter === filter.id ? "is-active" : undefined} onClick={() => setReferenceFilter(filter.id)}>
                                                {filter.label}
                                                {filter.count ? ` (${filter.count})` : ""}
                                            </button>
                                        ))}
                                    </div>
                                    <div className="creation-reference-panel-actions">
                                        {props.attachments.length ? (
                                            <button type="button" onClick={props.onClearAttachments} disabled={interactionBusy}>
                                                清空全部素材
                                            </button>
                                        ) : null}
                                        <Tooltip title="收起素材面板">
                                            <button type="button" className="creation-reference-panel-collapse" onClick={() => setReferencePanelExpanded(false)} aria-label="收起素材面板">
                                                <Minimize2 aria-hidden="true" />
                                            </button>
                                        </Tooltip>
                                    </div>
                                </div>
                            ) : null}
                            <div className="creation-reference-track-wrapper">
                                <div className="creation-reference-stack-shell">
                                    {trackState.canScrollLeft ? (
                                        <button type="button" className="creation-reference-track-button is-left" onClick={() => scrollAttachmentTrack(-1)} aria-label="向左浏览参考内容" title="向左浏览参考内容">
                                            <ChevronLeft aria-hidden="true" />
                                        </button>
                                    ) : null}
                                    <Reorder.Group<CreationAttachment[]>
                                        as="ul"
                                        ref={attachmentTrackRef}
                                        className={`creation-reference-track${trackState.isExpanded ? " is-expanded" : ""}${trackState.isDragging ? " is-dragging" : ""}${visibleAttachments.length ? "" : " is-empty"}`}
                                        axis="x"
                                        values={visibleAttachments}
                                        onReorder={reorderVisibleAttachments}
                                        layoutScroll
                                        role="list"
                                        aria-label="参考内容轨道"
                                        onScroll={updateTrackScrollState}
                                    >
                                        {visibleAttachments.map((item) => (
                                            <Reorder.Item<CreationAttachment>
                                                key={item.id}
                                                value={item}
                                                layout="position"
                                                drag={trackState.isExpanded && canDragReferences && !interactionBusy}
                                                className="creation-reference-stack-card"
                                                onPointerDown={beginCardDrag}
                                                onPointerMove={moveCardDrag}
                                                onPointerUp={endCardDrag}
                                                onPointerCancel={endCardDrag}
                                                onDragStart={() => {
                                                    setDropTargetReferenceId(null);
                                                    setTrackState((current) => ({ ...current, isDragging: true, isExpanded: true }));
                                                }}
                                                onDrag={(_, info) => {
                                                    if (creationAttachmentKind(item) !== "image") return;
                                                    const target = imageReferenceAtPoint(info.point.x, info.point.y);
                                                    setDropTargetReferenceId(target?.attachmentId !== item.id ? target?.id || null : null);
                                                }}
                                                onDragEnd={(_, info) => {
                                                    const target = creationAttachmentKind(item) === "image" ? imageReferenceAtPoint(info.point.x, info.point.y) : undefined;
                                                    setDropTargetReferenceId(null);
                                                    setTrackState((current) => ({ ...current, isDragging: false, isExpanded: true }));
                                                    if (target?.attachmentId && target.attachmentId !== item.id) props.onReplaceAttachment(target.attachmentId, item);
                                                }}
                                            >
                                                <CreationAttachmentThumbnail item={item} onPreview={previewAttachment} onRemove={props.onRemoveAttachment} />
                                            </Reorder.Item>
                                        ))}
                                        {!visibleAttachments.length && props.attachments.length ? <li className="creation-reference-filter-empty">该类型暂无参考内容</li> : null}
                                        {referencesSupported ? (
                                            <li className="creation-reference-add-slot">
                                                <Tooltip title={addReferenceLabel}>
                                                    <button type="button" className="creation-reference-add-button" onClick={props.onOpenLibrary} disabled={interactionBusy || !canAddMoreReferences} aria-label={addReferenceLabel}>
                                                        <Plus aria-hidden="true" />
                                                        <span>参考内容</span>
                                                    </button>
                                                </Tooltip>
                                            </li>
                                        ) : null}
                                    </Reorder.Group>
                                    {trackState.canScrollRight ? (
                                        <button type="button" className="creation-reference-track-button is-right" onClick={() => scrollAttachmentTrack(1)} aria-label="向右浏览参考内容" title="向右浏览参考内容">
                                            <ChevronRight aria-hidden="true" />
                                        </button>
                                    ) : null}
                                    {!trackState.isExpanded && props.attachments.length ? (
                                        <Tooltip title="查看全部">
                                            <button type="button" className="creation-reference-panel-expand" onClick={() => setReferencePanelExpanded(true)} aria-label={`查看全部 ${props.attachments.length} 个参考内容`} aria-expanded="false">
                                                <Maximize2 aria-hidden="true" />
                                            </button>
                                        </Tooltip>
                                    ) : null}
                                </div>
                            </div>
                        </div>
                    ) : null}
                </div>
            </div>
            <footer className="creation-chat-dock">
                <div className="creation-chat-controls">
                    {props.variant === "thread" && !workspaceTeamId ? <ModePicker mode={props.mode} onModeChange={props.onModeChange} /> : null}
                    {referencesSupported && !props.attachments.length ? (
                        <Tooltip title={addReferenceLabel}>
                            <button type="button" className="creation-chat-control" onClick={props.onOpenLibrary} disabled={interactionBusy || !canAddMoreReferences} aria-label={addReferenceLabel}>
                                <Plus aria-hidden="true" />
                                <span>参考内容</span>
                            </button>
                        </Tooltip>
                    ) : null}
                    <VoiceRecordingButton className="creation-voice-trigger" disabled={interactionBusy} onTranscribed={(text) => props.setPrompt(props.prompt.trim() ? `${props.prompt} ${text}` : text)} />
                    {canOptimizePrompt ? (
                        <Tooltip title="用 AI 优化提示词">
                            <button type="button" className="creation-chat-control" onClick={() => setPromptOptimizerOpen(true)} aria-label="优化提示词" aria-expanded={promptOptimizerOpen} aria-haspopup="dialog">
                                <PenLine />
                                <span>优化</span>
                            </button>
                        </Tooltip>
                    ) : null}
                    <ModelPicker
                        config={props.config}
                        value={props.model}
                        onChange={props.onModelChange}
                        capability={props.mode}
                        requirements={props.modelRequirements}
                        className="creation-model-picker"
                        placeholder={`选择${modeLabels[props.mode]}模型`}
                        showSelectedPrice={false}
                        showOptionPrices
                        variant="creation"
                    />
                    {props.mode === "video" && videoModeOptions.length > 0 && props.setVideoMode ? (
                        <VideoModeMenu value={props.videoMode ?? videoModeOptions[0]?.operation ?? "reference_to_video"} options={videoModeOptions} disabled={interactionBusy} onChange={props.setVideoMode} />
                    ) : null}
                    {props.mode === "video" || (props.mode === "image" && imageSettingsSupported) ? <GenerationSettingsMenu {...props} /> : null}
                    {props.mode === "video" ? <DurationMenu profile={props.videoProfile} seconds={props.seconds} onChange={props.setSeconds} /> : null}
                    {props.mode === "audio" ? <AudioSettingsMenu {...props} /> : null}
                    {props.mode === "text" ? (
                        <>
                            <Tooltip title={interactionBusy ? "生成中，此开关将在下次发送时生效" : props.textStreaming ? "流式输出已开启" : "流式输出已关闭"}>
                                <button type="button" className="creation-chat-control" aria-pressed={props.textStreaming} disabled={interactionBusy} onClick={() => props.setTextStreaming(!props.textStreaming)}>
                                    <Waves />
                                    <span>流式</span>
                                    {props.textStreaming ? <span className="size-1.5 rounded-full bg-blue-400 shrink-0 shadow-sm" /> : null}
                                </button>
                            </Tooltip>
                            <ThinkingControl levels={props.textThinkingLevels} value={props.textThinkingRequest} resolvedLevel={props.textThinkingLevel} onChange={props.setTextThinkingLevel} disabled={interactionBusy} />
                        </>
                    ) : null}
                    {!embedded && clearButton}
                </div>
                {embedded && clearButton}
                <ShadcnButton
                    variant="primary"
                    className={`creation-submit ${showCost ? "has-cost" : ""}`}
                    disabled={interactionBusy || !canSubmit}
                    style={
                        {
                            position: "relative",
                            color: "var(--jm-btn-primary-fg)",
                        } as CSSProperties
                    }
                    onClick={interactionBusy ? undefined : props.onSubmit}
                    aria-label={actionLabel}
                    title={!canSubmit && !interactionBusy ? "输入创作想法后即可生成" : actionLabel}
                >
                    {showWorkingGlow ? <WorkingGlow active color="var(--creation-text)" radius="var(--button-radius)" /> : null}
                    {showCost ? (
                        <span className="creation-submit-cost" title={routeQuote ? modelQuoteDescription(routeQuote) : undefined}>
                            <CreditSymbol />
                            <span>{routeQuote?.estimated ? `预估:${formattedCredits}` : formattedCredits}</span>
                        </span>
                    ) : null}
                    <span className="creation-submit-action" aria-hidden>
                        {showWorkingSpinner ? <LoaderCircle className="size-4 animate-spin" /> : <ArrowUp className="size-4" />}
                        <span>{showWorkingSpinner ? "生成中" : "开始创作"}</span>
                    </span>
                </ShadcnButton>
            </footer>
            {props.mode === "image" || props.mode === "video" ? (
                <MediaSettingsNotice
                    config={{ ...props.config, model: props.model }}
                    capability={props.mode}
                    onChange={(field, value) => {
                        if (field === "size") props.setRatio(value);
                        else if (field === "quality") props.setQuality(value);
                        else if (field === "imageResolution") props.setImageResolution(value);
                        else if (field === "imageParameters") props.setImageParameters(value);
                        else if (field === "count") props.setCount(value);
                        else if (field === "videoSeconds") props.setSeconds(value);
                        else if (field === "vquality") props.setVideoQuality(value);
                    }}
                />
            ) : null}
            <CreationMediaPreviewModal
                url={previewUrl}
                storageKey={previewStorageKey}
                type={previewType}
                onClose={() => {
                    setPreviewUrl("");
                    setPreviewStorageKey(undefined);
                }}
            />
        </SpotlightSurface>
    );
    const composer = embedded ? (
        surface
    ) : (
        <div className="creation-composer-shell">
            <div className="creation-composer-shell-inner">{surface}</div>
        </div>
    );

    if (!promptOptimizerOpen) return composer;

    return (
        <Suspense fallback={composer}>
            <LegacyAntdScope>
                <CanvasPromptOptimizerDrawer
                    open={promptOptimizerOpen}
                    prompt={props.prompt}
                    generationMode={props.mode === "video" ? "video" : "image"}
                    targetModel={modelOptionName(props.model) || props.model}
                    targetProtocol={priceChannel.modelCosts?.find((item) => item.model === modelOptionName(props.model))?.protocol || priceChannel.interfaceType}
                    config={props.config}
                    optimizerModel={props.config.textModel}
                    references={optimizerReferences}
                    provider={props.promptOptimizerProvider}
                    onClose={() => setPromptOptimizerOpen(false)}
                    onApply={props.setPrompt}
                >
                    {composer}
                </CanvasPromptOptimizerDrawer>
            </LegacyAntdScope>
        </Suspense>
    );
}

const creationModeItems: { mode: CreationMode; icon: ReactNode; label: string }[] = [
    { mode: "video", icon: <Film />, label: "视频" },
    { mode: "image", icon: <ImageIcon />, label: "图片" },
    { mode: "audio", icon: <Music2 />, label: "音乐" },
    { mode: "text", icon: <MessageSquareText />, label: "文本" },
];

type CreationModeKey = CreationMode | "agent";

const homeModeOptions: { mode: CreationModeKey; icon: ReactNode; label: string }[] = workspaceTeamId ? creationModeItems.filter((item) => item.mode === "text") : [...creationModeItems, { mode: "agent", icon: <Orbit />, label: "Agent" }];

export function CreationModeCard({
    mode,
    agentActive,
    onModeChange,
    onAgentSelect,
    headerAction,
    children,
}: {
    mode: CreationMode;
    agentActive: boolean;
    onModeChange: (mode: CreationMode) => void;
    onAgentSelect: () => void;
    headerAction?: ReactNode;
    children: ReactNode;
}) {
    const reducedMotion = useReducedMotion();
    const activeKey: CreationModeKey = agentActive ? "agent" : mode;
    return (
        <div className="creation-mode-card">
            <div className="creation-mode-card-inner">
                <div className="creation-mode-top">
                    <LayoutGroup id="creation-mode-pills">
                        <div className="creation-mode-pills" role="group" aria-label="创作模式" data-active-mode={activeKey}>
                            {homeModeOptions.map(({ mode: next, icon, label }) => {
                                const active = activeKey === next;
                                return (
                                    <button
                                        key={next}
                                        type="button"
                                        className="creation-mode-pill"
                                        data-mode={next}
                                        aria-pressed={active}
                                        aria-label={next === "agent" ? label : `${label}生成`}
                                        onClick={() => {
                                            if (next === activeKey) return;
                                            if (next === "agent") onAgentSelect();
                                            else onModeChange(next);
                                        }}
                                    >
                                        {active ? <motion.span layoutId="creation-mode-pill-indicator" className="creation-mode-pill-indicator" aria-hidden transition={reducedMotion ? { duration: 0 } : aceternityMotion.spring.dock} /> : null}
                                        {icon}
                                        <span>{label}</span>
                                        {next === "agent" && <i className="creation-mode-spark" aria-hidden />}
                                    </button>
                                );
                            })}
                        </div>
                    </LayoutGroup>
                    {headerAction ? <div className="creation-mode-top-action">{headerAction}</div> : null}
                </div>
                <div className="creation-mode-panel">{children}</div>
            </div>
        </div>
    );
}

function CreationModeTabs({ mode, onModeChange, orientation = "horizontal" }: { mode: CreationMode; onModeChange: (mode: CreationMode) => void; orientation?: "horizontal" | "vertical" }) {
    const reducedMotion = useReducedMotion();
    const indicator = (pressed: boolean) => (pressed ? <motion.span layoutId={`creation-mode-indicator-${orientation}`} className="creation-mode-indicator" aria-hidden transition={reducedMotion ? { duration: 0 } : aceternityMotion.spring.dock} /> : null);
    return (
        <LayoutGroup id={`creation-mode-tabs-${orientation}`}>
            <div
                className="creation-mode-tabs"
                role="group"
                aria-label="创作模式"
                data-active-mode={mode}
                data-orientation={orientation}
                style={{ gridTemplateColumns: orientation === "vertical" ? "minmax(0, 1fr)" : `repeat(${creationModeItems.length}, minmax(0, 1fr))` }}
            >
                {creationModeItems.map((item) => (
                    <button key={item.mode} type="button" className="creation-mode-button" data-mode={item.mode} aria-pressed={item.mode === mode} aria-label={`${item.label}生成`} onClick={() => onModeChange(item.mode)}>
                        {indicator(item.mode === mode)}
                        {item.icon}
                        <span>{item.label}</span>
                    </button>
                ))}
            </div>
        </LayoutGroup>
    );
}

function ModePicker({ mode, onModeChange }: { mode: CreationMode; onModeChange: (mode: CreationMode) => void }) {
    return <CreationModeTabs mode={mode} onModeChange={onModeChange} />;
}

function VideoModeMenu({ value, options, disabled, onChange }: { value: string; options: VideoGenerationModeOption[]; disabled?: boolean; onChange: (operation: string) => void }) {
    const [open, setOpen] = useState(false);
    const active = options.find((item) => item.operation === value) || options[0];
    if (!active) return null;
    return (
        <ShadcnPopover open={open} onOpenChange={setOpen}>
            <ShadcnPopoverTrigger asChild>
                <button type="button" className="creation-chat-control" disabled={disabled} aria-label={`视频生成模式：${active.label}`} aria-expanded={open}>
                    <Sparkles aria-hidden="true" />
                    <span>{active.shortLabel}</span>
                    <ChevronDown className={open ? "is-open" : ""} />
                </button>
            </ShadcnPopoverTrigger>
            <ShadcnPopoverContent align="start" side="bottom" className="creation-control-popover creation-control-popover-surface w-auto p-2">
                <div className="w-[272px] space-y-1 p-1" role="listbox" aria-label="视频生成模式">
                    <div className="px-2 pb-1 pt-0.5 text-[11px] font-medium text-[var(--user-ink-soft)]">视频生成模式（按当前模型支持）</div>
                    {options.map((option) => {
                        const selected = option.operation === active.operation;
                        return (
                            <button
                                key={option.operation}
                                type="button"
                                role="option"
                                aria-selected={selected}
                                className={`flex w-full items-start gap-2.5 rounded-xl px-2.5 py-2 text-left transition cursor-pointer ${
                                    selected ? "bg-[var(--jm-surface-hover)] text-[var(--user-ink)]" : "text-[var(--user-ink-muted)] hover:bg-[var(--jm-surface-elevated)] hover:text-[var(--user-ink)]"
                                }`}
                                onClick={() => {
                                    onChange(option.operation);
                                    setOpen(false);
                                }}
                            >
                                <Sparkles className="mt-0.5 size-3.5 shrink-0 opacity-80" aria-hidden="true" />
                                <span className="min-w-0 flex-1">
                                    <span className="flex items-center gap-1.5 text-[13px] font-medium leading-tight">
                                        <span>{option.label}</span>
                                        {option.operation === "reference_to_video" ? <span className="rounded px-1 py-0.5 text-[10px] font-medium bg-[var(--jm-accent-soft)] text-[var(--user-ink)]">默认</span> : null}
                                    </span>
                                    <span className="mt-0.5 block text-[11px] leading-4 text-[var(--user-ink-soft)]">{option.description}</span>
                                </span>
                                {selected ? <Check className="mt-0.5 size-3.5 shrink-0 text-[var(--user-ink)]" aria-hidden="true" /> : null}
                            </button>
                        );
                    })}
                </div>
            </ShadcnPopoverContent>
        </ShadcnPopover>
    );
}

const AUDIO_CREATION_MODE_LABELS = {
    music: "音乐 / 配乐",
    tts: "人声朗读",
    unified_edit: "参考配音",
} as const;

function AudioSettingsMenu(props: ComposerProps) {
    const [open, setOpen] = useState(false);
    const [voiceSearch, setVoiceSearch] = useState("");
    const profile = audioProtocolProfileForConfig(props.config);
    const referenceAudioCount = props.attachments.filter((item) => creationAttachmentKind(item) === "audio").length;
    const audioMode = resolveAudioModeForConfig(props.config, props.audioMode, referenceAudioCount);
    const audioFormat = props.audioFormat ?? profile.defaultFormat;
    const audioVoice = props.audioVoice ?? "";
    const audioSpeed = props.audioSpeed ?? "1";
    const audioInstructions = props.audioInstructions ?? "";
    const formats = audioFormatOptionsForConfig(props.config);
    const format = normalizeAudioFormatForConfig(props.config, audioFormat);
    const voices = audioVoiceOptionsForConfig(props.config);
    const voice = normalizeAudioVoiceForConfig(props.config, audioVoice);
    const speed = normalizeAudioSpeedForConfig(props.config, audioSpeed);
    const modeLabel = AUDIO_CREATION_MODE_LABELS[audioMode];
    const voiceLabel = audioVoiceLabelForConfig(props.config, voice);
    const isDoubao = profile.protocol === "doubao-streaming-tts";
    const isVolcengineArk = profile.protocol === "volcengine-ark-audio";
    const showVoiceSection = !isVolcengineArk && !(isDoubao && referenceAudioCount >= 3);
    const filteredVoices = useMemo(() => {
        const keyword = voiceSearch.trim().toLowerCase();
        if (!keyword) return voices.slice(0, 24);
        return voices.filter((item) => item.label.toLowerCase().includes(keyword) || item.value.toLowerCase().includes(keyword)).slice(0, 48);
    }, [voiceSearch, voices]);
    const summaryPrimary = isVolcengineArk
        ? referenceAudioCount > 0
            ? `参考音频 ${referenceAudioCount} 段`
            : "参考音频 / 提示词"
        : audioMode === "music"
          ? "音乐 / 配乐"
          : audioMode === "unified_edit" && referenceAudioCount > 0
            ? `参考配音 ${referenceAudioCount} 段`
            : voiceLabel || modeLabel;
    const summaryParts = [summaryPrimary, audioFormatLabelForConfig(props.config, format), ...(audioMode === "music" ? [] : [audioSpeedLabel(speed)])];
    const summary = summaryParts.join(" · ");
    const appendStyleTag = (tag: string) => {
        const next = props.prompt.trim() ? `${props.prompt.trim()}，${tag}` : tag;
        props.setPrompt(next);
        if (profile.supportsInstructions && !audioInstructions.trim()) props.setAudioInstructions?.(tag);
    };
    const quickSpeeds = ["0.75", "1", "1.25", "1.5"].filter((item) => Number(item) >= profile.speedMin && Number(item) <= profile.speedMax);
    return (
        <ShadcnPopover open={open} onOpenChange={setOpen}>
            <ShadcnPopoverTrigger asChild>
                <button type="button" className="creation-chat-control" aria-label={`音乐与音频设置：${summary}`} aria-expanded={open}>
                    <SlidersHorizontal />
                    <span>{summary}</span>
                    <ChevronDown className={open ? "is-open" : ""} />
                </button>
            </ShadcnPopoverTrigger>
            <ShadcnPopoverContent align="start" side="bottom" className="creation-control-popover creation-control-popover-surface w-auto p-3">
                <div className="creation-parameter-menu w-[348px] max-w-[calc(100vw-32px)] space-y-3">
                    {profile.protocol ? (
                        <div className="rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-2 text-[11px] leading-4 text-[var(--user-ink-muted)]">
                            <div className="font-medium text-[var(--user-ink)]">{profile.label}</div>
                            {profile.referenceHint ? <div className="mt-0.5">{profile.referenceHint}</div> : null}
                        </div>
                    ) : null}
                    {profile.supportedModes.length > 1 ? (
                        <SettingSection title="创作用途" value={modeLabel}>
                            <div
                                className="creation-choice-grid is-resolution"
                                style={profile.supportedModes.length === 2 ? { gridTemplateColumns: "repeat(2, minmax(0, 1fr))" } : undefined}
                            >
                                {profile.supportedModes.map((optionValue) => (
                                    <button key={optionValue} type="button" aria-pressed={audioMode === optionValue} className={audioMode === optionValue ? "is-selected" : ""} onClick={() => props.setAudioMode?.(optionValue)}>
                                        {AUDIO_CREATION_MODE_LABELS[optionValue]}
                                    </button>
                                ))}
                            </div>
                        </SettingSection>
                    ) : null}
                    {audioMode === "music" ? (
                        <SettingSection title="快捷曲风灵感" value="点击追加">
                            <div className="flex flex-wrap gap-1.5">
                                {musicStylePresets.map((preset) => (
                                    <button
                                        key={preset.id}
                                        type="button"
                                        className="rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-1 text-xs text-[var(--user-ink-muted)] transition hover:border-[var(--jm-accent-border)] hover:text-[var(--user-ink)] cursor-pointer"
                                        onClick={() => appendStyleTag(preset.tag)}
                                    >
                                        + {preset.label}
                                    </button>
                                ))}
                            </div>
                        </SettingSection>
                    ) : null}
                    <SettingSection title="输出格式" value={audioFormatLabelForConfig(props.config, format)}>
                        <div className="creation-choice-grid is-count">
                            {formats.map((option) => (
                                <button key={option.value} type="button" aria-pressed={format === option.value} className={format === option.value ? "is-selected" : ""} onClick={() => props.setAudioFormat?.(option.value)}>
                                    {option.label}
                                </button>
                            ))}
                        </div>
                    </SettingSection>
                    {isVolcengineArk ? (
                        <SettingSection title="音色来源" value={referenceAudioCount > 0 ? `已选 ${referenceAudioCount} 段参考音频` : "按提示词生成"}>
                            <p className="text-xs leading-5 text-[var(--user-ink-muted)]">
                                火山方舟音频无需填写音色 ID；可在左下角上传最多 3 段参考音频复刻音色，不传参考音频时直接按提示词生成。
                            </p>
                        </SettingSection>
                    ) : showVoiceSection ? (
                        <SettingSection title="音色" value={voiceLabel || (isDoubao ? "按提示词生成" : "默认")}>
                            <div className="space-y-2">
                                <div className="flex items-center gap-1.5">
                                    <input
                                        type="text"
                                        aria-label="输入音色 ID 或搜索音色"
                                        value={voiceSearch || (voices.some((item) => item.value === voice) ? "" : voice)}
                                        placeholder={voices.length > 24 ? `搜索 ${voices.length} 种音色，或直接输入复刻音色 ID` : profile.voiceInputPlaceholder || "输入音色 ID"}
                                        className="w-full rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-1.5 text-xs text-[var(--user-ink)] placeholder:text-[var(--user-ink-muted)] focus:border-[var(--jm-accent-border)] focus:outline-none"
                                        onChange={(event) => {
                                            const raw = event.target.value;
                                            setVoiceSearch(raw);
                                            const trimmed = raw.trim();
                                            if (!trimmed) {
                                                if (isDoubao) props.setAudioVoice?.("");
                                                else if (!voices.some((item) => item.value === voice)) props.setAudioVoice?.(profile.normalizeVoice(""));
                                                return;
                                            }
                                            // 中文关键词只用于筛选预设音色列表，避免搜索词覆盖真实音色 ID；
                                            // 输入英文/数字/下划线等音色 ID 时直接作为自定义或复刻音色生效。
                                            if (!/[\u4e00-\u9fa5]/.test(trimmed)) {
                                                props.setAudioVoice?.(trimmed);
                                            }
                                        }}
                                    />
                                    {(voiceSearch || (isDoubao && voice) || (!isDoubao && voice && !voices.some((item) => item.value === voice))) ? (
                                        <button
                                            type="button"
                                            className="shrink-0 rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2 py-1.5 text-xs text-[var(--user-ink-muted)] hover:text-[var(--user-ink)] cursor-pointer"
                                            onClick={() => {
                                                setVoiceSearch("");
                                                props.setAudioVoice?.(isDoubao ? "" : profile.normalizeVoice(""));
                                            }}
                                        >
                                            清空
                                        </button>
                                    ) : null}
                                </div>
                                {filteredVoices.length ? (
                                    <div className="flex max-h-[136px] flex-wrap gap-1.5 overflow-y-auto pr-0.5">
                                        {filteredVoices.map((option) => (
                                            <button
                                                key={option.value}
                                                type="button"
                                                aria-pressed={voice === option.value}
                                                className={`rounded-lg border px-2 py-1 text-xs transition cursor-pointer ${
                                                    voice === option.value
                                                        ? "border-[var(--jm-accent-border)] bg-[var(--jm-surface-hover)] text-[var(--user-ink)]"
                                                        : "border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] text-[var(--user-ink-muted)] hover:text-[var(--user-ink)]"
                                                }`}
                                                onClick={() => {
                                                    setVoiceSearch("");
                                                    props.setAudioVoice?.(option.value);
                                                }}
                                            >
                                                {option.label}
                                            </button>
                                        ))}
                                    </div>
                                ) : (
                                    <p className="text-[11px] text-[var(--user-ink-muted)]">未匹配到预设音色，将直接使用你输入的自定义音色 ID。</p>
                                )}
                                {!voiceSearch && voices.length > 24 ? (
                                    <p className="text-[11px] text-[var(--user-ink-muted)]">当前展示前 24 个常用音色，输入关键词可搜索全部 {voices.length} 个音色或直接填复刻 ID。</p>
                                ) : null}
                            </div>
                        </SettingSection>
                    ) : null}
                    <SettingSection title={`语速（${profile.speedMin}x ~ ${profile.speedMax}x）`} value={audioSpeedLabel(speed)}>
                        <div className="space-y-2">
                            <div className="creation-choice-grid is-count">
                                {quickSpeeds.map((value) => (
                                    <button key={value} type="button" aria-pressed={speed === value} className={speed === value ? "is-selected" : ""} onClick={() => props.setAudioSpeed?.(value)}>
                                        {audioSpeedLabel(value)}
                                    </button>
                                ))}
                            </div>
                            <div className="flex items-center gap-2">
                                <input
                                    type="range"
                                    aria-label="自定义语速滑块"
                                    min={profile.speedMin}
                                    max={profile.speedMax}
                                    step={0.05}
                                    value={Number(speed)}
                                    className="flex-1 accent-[var(--jm-accent)] cursor-pointer"
                                    onChange={(event) => props.setAudioSpeed?.(normalizeAudioSpeedForConfig(props.config, event.target.value))}
                                />
                                <span className="w-11 text-right text-xs tabular-nums text-[var(--user-ink-muted)]">{audioSpeedLabel(speed)}</span>
                            </div>
                        </div>
                    </SettingSection>
                    {profile.supportsInstructions ? (
                        <SettingSection title="声音指令（可选）" value={audioInstructions.trim() ? "已填写" : "不限制"}>
                            <textarea
                                aria-label="声音情绪与风格指令"
                                rows={2}
                                value={audioInstructions}
                                placeholder="例如：温暖沉稳的纪录片旁白，语气自然克制，停顿简短"
                                className="w-full resize-none rounded-lg border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-2.5 py-1.5 text-xs text-[var(--user-ink)] placeholder:text-[var(--user-ink-muted)] focus:border-[var(--jm-accent-border)] focus:outline-none"
                                onChange={(event) => props.setAudioInstructions?.(event.target.value)}
                            />
                        </SettingSection>
                    ) : null}
                </div>
            </ShadcnPopoverContent>
        </ShadcnPopover>
    );
}

function GenerationSettingsMenu(props: ComposerProps) {
    const [open, setOpen] = useState(false);
    // 张数上限与发送时的实际单数保持一致。
    const imageBatchLimit = Math.min(15, useGenerationBatchLimit());
    const activeQualityOptions = props.imageProfile.quality.values.map((value) => qualityOptions.find((item) => item.value === value) || { value, label: imageQualityLabel(value), description: "模型支持的质量/分辨率" });
    const qualityLabel = activeQualityOptions.find((item) => item.value === props.quality)?.label || qualityOptions.find((item) => item.value === props.quality)?.label || props.quality || "自动";
    // 尺寸/比例/分辨率选项取同显示名分组内全部模型的并集，路由模型只决定发送参数。
    const mergedProfile = mergedImageCapabilityConfig(props.config, props.model || props.config.imageModel);
    const usesImageResolutionPicker = props.mode === "image" && supportsImageResolutionPresets(mergedProfile.size);
    const imageResolutionOptions = usesImageResolutionPicker ? buildImageResolutionOptions(mergedProfile.size.values) : [];
    const ratios = props.videoProfile.ratios;
    const referenceImageSize = props.mode === "image" && mergedProfile.size.allowCustom ? props.referenceImageSize : undefined;
    const referenceImageSizeValue = referenceImageSize ? String(referenceImageSize.width) + "x" + String(referenceImageSize.height) : "";
    const referenceImageSizeLabel = referenceImageSize ? String(referenceImageSize.width) + " × " + String(referenceImageSize.height) : "";
    const referenceImageSizeSelected = Boolean(referenceImageSizeValue && props.ratio === referenceImageSizeValue);
    const resolutions = props.mode === "video" ? props.videoProfile.resolutions.map((value) => ({ value: value.replace(/p$/i, ""), label: videoResolutionLabel(value) })) : resolutionOptions;
    const selectReferenceImageSize = () => {
        if (!referenceImageSizeValue) return;
        props.setRatio(referenceImageSizeValue);
    };
    const videoResolutionSupported = props.mode === "video" && resolutions.length > 0;
    const imageSummary = [
        ...(mergedProfile.size.parameter !== "none" ? [referenceImageSizeSelected ? referenceImageSizeLabel : usesImageResolutionPicker ? formatImageResolutionSize(props.ratio, imageResolutionOptions) : props.ratio] : []),
        ...(props.imageProfile.quality.supported ? [qualityLabel] : []),
        ...(imageBatchLimit > 1 ? [props.count] : []),
    ].join(" · ");
    const videoRatioSupported = props.mode === "video" && ratios.length > 0;
    const summary = props.mode === "video" ? [...(videoRatioSupported ? [props.ratio] : []), ...(videoResolutionSupported ? [videoResolutionLabel(props.videoQuality)] : [])].join(" · ") : imageSummary;
    const panel =
        props.mode === "image" && props.imageProfile.parameters ? (
            <div className="creation-parameter-menu max-h-[65vh] overflow-y-auto">
                <Suspense
                    fallback={
                        <div className="flex justify-center py-6">
                            <ShadcnSpinner size="sm" />
                        </div>
                    }
                >
                    <LegacyAntdScope>
                        <ImageParameterFields
                            profile={props.imageProfile}
                            countLimit={imageBatchLimit}
                            config={{ size: props.ratio, quality: props.quality, imageResolution: props.imageResolution, imageParameters: props.imageParameters, count: props.count, transparentBackground: props.config.transparentBackground }}
                            onChange={(key, value) => {
                                const setters = {
                                    size: props.setRatio,
                                    quality: props.setQuality,
                                    imageResolution: props.setImageResolution,
                                    imageParameters: props.setImageParameters,
                                    count: props.setCount,
                                    transparentBackground: props.setTransparentBackground,
                                };
                                setters[key](value);
                            }}
                        />
                    </LegacyAntdScope>
                </Suspense>
            </div>
        ) : (
            <div className="creation-parameter-menu">
                {props.mode === "image" ? (
                    <ImageSizePicker
                        profile={mergedProfile}
                        size={props.ratio}
                        quality={props.quality}
                        imageResolution={props.imageResolution}
                        onChange={(size, quality, resolution) => {
                            props.setRatio(size);
                            if (quality) props.setQuality(quality);
                            if (resolution) props.setImageResolution(resolution);
                        }}
                    />
                ) : videoRatioSupported ? (
                    <SettingSection title="画幅" value={props.ratio}>
                        <div className="creation-choice-grid is-ratio">
                            {ratios.map((value) => (
                                <button key={value} type="button" aria-pressed={value === props.ratio} className={value === props.ratio ? "is-selected" : ""} onClick={() => props.setRatio(value)}>
                                    <span className="creation-ratio-preview">
                                        <span style={ratioPreviewStyle(value)} />
                                    </span>
                                    <span>{value}</span>
                                </button>
                            ))}
                        </div>
                    </SettingSection>
                ) : null}
                {props.mode === "image" && referenceImageSizeValue ? (
                    <button type="button" className="creation-custom-trigger" onClick={selectReferenceImageSize}>
                        使用参考图尺寸 · {referenceImageSizeLabel}
                    </button>
                ) : null}
                {props.mode === "video" ? (
                    videoResolutionSupported ? (
                        <SettingSection title="清晰度" value={videoResolutionLabel(props.videoQuality)}>
                            <div className="creation-choice-grid is-resolution">
                                {resolutions.map((option) => (
                                    <button key={option.value} type="button" aria-pressed={option.value === props.videoQuality} className={option.value === props.videoQuality ? "is-selected" : ""} onClick={() => props.setVideoQuality(option.value)}>
                                        {option.label}
                                    </button>
                                ))}
                            </div>
                        </SettingSection>
                    ) : null
                ) : (
                    <>
                        {props.imageProfile.quality.supported && !imageResolutionUsesQuality(mergedProfile) ? (
                            <SettingSection title={activeQualityOptions.some((item) => item.value === "1k" || item.value === "2k") ? "分辨率" : "图片质量"} value={qualityLabel}>
                                <div className="creation-choice-grid is-quality">
                                    {activeQualityOptions.map((option) => (
                                        <button key={option.value} type="button" aria-pressed={option.value === props.quality} className={option.value === props.quality ? "is-selected" : ""} onClick={() => props.setQuality(option.value)}>
                                            <span>{option.label}</span>
                                            <small>{option.description}</small>
                                        </button>
                                    ))}
                                </div>
                            </SettingSection>
                        ) : null}
                        {imageBatchLimit > 1 ? (
                            <SettingSection title="生成张数" value={`${props.count} 张`}>
                                <div className="creation-parameter-content">
                                    <div className="creation-choice-grid is-count">
                                        {countOptions
                                            .filter((option) => Number(option) <= imageBatchLimit)
                                            .map((option) => (
                                                <button key={option} type="button" aria-pressed={option === props.count} className={option === props.count ? "is-selected" : ""} onClick={() => props.setCount(option)}>
                                                    {option}
                                                </button>
                                            ))}
                                    </div>
                                    <label className="creation-custom-value">
                                        <span>自定义</span>
                                        <input
                                            inputMode="numeric"
                                            pattern="[0-9]*"
                                            value={props.count}
                                            onChange={(event) => props.setCount(String(Math.max(1, Math.min(imageBatchLimit, Number(event.target.value) || 1))))}
                                            aria-label={`生成张数，范围 1 到 ${imageBatchLimit}`}
                                        />
                                        <em>张</em>
                                    </label>
                                </div>
                            </SettingSection>
                        ) : null}
                    </>
                )}
            </div>
        );
    return (
        <ShadcnPopover open={open} onOpenChange={setOpen}>
            <ShadcnPopoverTrigger asChild>
                <button type="button" className="creation-chat-control" aria-label={`生成设置：${summary}`}>
                    <SlidersHorizontal />
                    <span>{summary}</span>
                    <ChevronDown className={open ? "is-open" : ""} />
                </button>
            </ShadcnPopoverTrigger>
            <ShadcnPopoverContent align="center" side="bottom" className="creation-control-popover creation-control-popover-surface w-auto p-3">
                {panel}
            </ShadcnPopoverContent>
        </ShadcnPopover>
    );
}

function SettingSection({ title, value, children }: { title: string; value?: string; children: ReactNode }) {
    return (
        <section className="creation-parameter-section">
            <header>
                <h3>{title}</h3>
                {value ? <span>{value}</span> : null}
            </header>
            {children}
        </section>
    );
}

// 首页与 Agent 共用离散档位滑条，保留模型默认意图，不把它提前固化为某个档位。
function ThinkingControl({ levels, value, resolvedLevel, onChange, disabled }: { levels: ThinkingLevel[]; value: ThinkingRequest; resolvedLevel: ThinkingLevel | ""; onChange: (value: ThinkingRequest) => void; disabled: boolean }) {
    if (!levels.length) return null;
    return (
        <div className="creation-thinking-inline">
            <ThinkingLevelSlider levels={levels} value={value} resolvedLevel={resolvedLevel} onChange={onChange} disabled={disabled} />
        </div>
    );
}

function DurationMenu({ profile, seconds, onChange, protocol }: { profile: VideoCapabilityConfig; seconds: string; onChange: (value: string) => void; protocol?: string }) {
    const [open, setOpen] = useState(false);
    const value = Number(normalizeVideoValue(profile, { seconds }, protocol).seconds);
    const presets = profile.duration.selection === "enum" ? videoDurationOptions(profile) : [];
    const fallbackPreset = presets.length ? presets : [profile.duration.default];
    const min = profile.duration.selection === "range" ? profile.duration.min || 1 : Math.min(...fallbackPreset);
    const max = profile.duration.selection === "range" ? Math.max(min, profile.duration.max || min) : Math.max(...fallbackPreset);
    const step = Math.max(1, profile.duration.step || 1);
    const durationControl =
        profile.duration.selection === "range" ? (
            <>
                <input className="h-8 w-full" style={{ accentColor: "var(--creation-text)" }} type="range" min={min} max={max} step={step} value={value} aria-label="视频时长（秒）" onChange={(event) => onChange(event.target.value)} />
                <div className="flex justify-between px-0.5 text-[var(--fs-tiny)] text-[var(--creation-muted)]">
                    <span>{min}s</span>
                    <span>{max}s</span>
                </div>
                <label className="creation-custom-value is-duration">
                    <span>自定义时长</span>
                    <span className="creation-duration-custom-field">
                        <input
                            type="number"
                            min={min}
                            max={max}
                            step={step}
                            inputMode="numeric"
                            value={seconds}
                            onFocus={(event) => event.currentTarget.select()}
                            onBlur={() => onChange(String(value))}
                            onChange={(event) => onChange(event.target.value)}
                            aria-label="自定义视频时长，单位秒"
                        />
                        <em>秒</em>
                    </span>
                </label>
            </>
        ) : (
            <div className="creation-duration-choices">
                {presets.map((item) => (
                    <button key={item} type="button" className={item === value ? "is-selected" : ""} onClick={() => onChange(String(item))}>
                        {item}s
                    </button>
                ))}
            </div>
        );
    return (
        <ShadcnPopover open={open} onOpenChange={setOpen}>
            <ShadcnPopoverTrigger asChild>
                <button type="button" className="creation-chat-control is-duration" aria-label={`视频时长：${value}秒`}>
                    <Clock3 />
                    <span>{value}s</span>
                    <ChevronDown className={open ? "is-open" : ""} />
                </button>
            </ShadcnPopoverTrigger>
            <ShadcnPopoverContent align="center" side="bottom" className="creation-control-popover creation-control-popover-surface w-auto p-3">
                <div className="creation-duration-menu">
                    <div className="creation-duration-heading">
                        <span>时长</span>
                        <strong>{value} 秒</strong>
                    </div>
                    {durationControl}
                </div>
            </ShadcnPopoverContent>
        </ShadcnPopover>
    );
}

function ratioPreviewStyle(value: string) {
    const [width, height] = value.replace("x", ":").split(":").map(Number);
    if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return { width: 10, height: 10 };
    // 画幅容器的可用空间是 14×10；同时计算宽高，避免 CSS 的 max-width/max-height 把宽银幕比例压扁。
    const scale = Math.min(14 / width, 10 / height);
    return { width: Math.max(4, Math.round(width * scale)), height: Math.max(4, Math.round(height * scale)) };
}
