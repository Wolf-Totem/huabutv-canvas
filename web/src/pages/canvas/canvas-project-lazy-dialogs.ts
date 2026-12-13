import { lazy } from "react";

// 画布工作台按需打开的重型弹窗与子视图：首次进入画布不下载这些工具包，打开对应功能时再懒加载。
export const CanvasDramaAdoptModal = lazy(() => import("@/components/canvas/canvas-drama-adopt-modal").then((m) => ({ default: m.CanvasDramaAdoptModal })));
export const CanvasProjectAssetModal = lazy(() => import("@/components/canvas/canvas-project-asset-modal").then((m) => ({ default: m.CanvasProjectAssetModal })));
export const CanvasCharacterLibraryModal = lazy(() => import("@/components/canvas/canvas-character-library-modal").then((m) => ({ default: m.CanvasCharacterLibraryModal })));
export const CanvasPoseLibraryModal = lazy(() => import("@/components/canvas/canvas-pose-library-modal").then((m) => ({ default: m.CanvasPoseLibraryModal })));
export const CanvasCharacterReferenceModal = lazy(() => import("@/components/canvas/canvas-character-reference-modal").then((m) => ({ default: m.CanvasCharacterReferenceModal })));
export const CanvasMediaVersionModal = lazy(() => import("@/components/canvas/canvas-media-version-modal").then((m) => ({ default: m.CanvasMediaVersionModal })));
export const CanvasVideoFrameDialog = lazy(() => import("@/components/canvas/canvas-video-frame-dialog").then((m) => ({ default: m.CanvasVideoFrameDialog })));
export const CanvasVideoSegmentDialog = lazy(() => import("@/components/canvas/canvas-video-segment-dialog").then((m) => ({ default: m.CanvasVideoSegmentDialog })));
export const CanvasVideoEnhanceDialog = lazy(() => import("@/components/canvas/canvas-video-enhance-dialog").then((m) => ({ default: m.CanvasVideoEnhanceDialog })));
export const CanvasVideoDepthDialog = lazy(() => import("@/components/canvas/canvas-video-depth-dialog").then((m) => ({ default: m.CanvasVideoDepthDialog })));
export const CanvasNodeAnglePanel = lazy(() => import("@/components/canvas/canvas-node-angle-dialog").then((m) => ({ default: m.CanvasNodeAnglePanel })));
export const CanvasNodeLightingPanel = lazy(() => import("@/components/canvas/canvas-node-lighting-dialog").then((m) => ({ default: m.CanvasNodeLightingPanel })));
export const CanvasNodeSearchModal = lazy(() => import("@/components/canvas/canvas-node-search-modal").then((m) => ({ default: m.CanvasNodeSearchModal })));
export const CanvasUploadModal = lazy(() => import("@/components/canvas/canvas-upload-modal").then((m) => ({ default: m.CanvasUploadModal })));
export const CanvasPanoramaConfigModal = lazy(() => import("@/components/canvas/canvas-panorama-config-modal").then((m) => ({ default: m.CanvasPanoramaConfigModal })));
export const CanvasShareModal = lazy(() => import("@/components/canvas/canvas-share-modal").then((m) => ({ default: m.CanvasShareModal })));
export const StoryboardAssetPickerModal = lazy(() => import("@/components/canvas/storyboard-asset-picker-modal").then((m) => ({ default: m.StoryboardAssetPickerModal })));
export const BatchGenerationSettingsDialog = lazy(() => import("@/components/canvas/batch-generation-settings-dialog").then((m) => ({ default: m.BatchGenerationSettingsDialog })));
export const CanvasAudioStemDialog = lazy(() => import("@/components/canvas/canvas-audio-stem-dialog").then((m) => ({ default: m.CanvasAudioStemDialog })));
export const CanvasAssetView = lazy(() => import("@/components/canvas/canvas-asset-view").then((m) => ({ default: m.CanvasAssetView })));
