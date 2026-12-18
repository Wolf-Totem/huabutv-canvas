import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AudioSettingsPanel } from "../src/components/audio-settings-panel";
import { buildNodeConfig } from "../src/components/canvas/canvas-node-prompt-config";
import { canvasThemes } from "../src/lib/canvas-theme";
import { createModelChannel, defaultConfig } from "../src/stores/use-config-store";
import { readNodeGenerationSpec, specFromConfig, synchronizeGenerationSpec } from "../src/lib/canvas/generation-contract";
import { CanvasNodeType, type CanvasNodeData } from "../src/types/canvas";
import { canvasAudioSource } from "../src/lib/audio-generation";

const theme = Object.values(canvasThemes)[0];
const config = {
    ...defaultConfig,
    interfaceType: "doubao-streaming-tts",
    model: "seed-audio-1.0",
    audioModel: "seed-audio-1.0",
    channels: [createModelChannel({ id: "doubao", models: ["seed-audio-1.0"], interfaceType: "doubao-streaming-tts" })],
    audioVoice: "",
    audioSpeed: "",
};

describe("canvas audio settings", () => {
    test("stale voice bindings remain recoverable without crashing", () => {
        const html = renderToStaticMarkup(
            <AudioSettingsPanel
                config={{ ...config, audioMode: "unified_edit", audioVoiceBindings: [{ characterNodeId: "c", audioNodeId: "removed" }] }}
                referenceAudioLabels={["音频1"]}
                references={[
                    { id: "c", nodeId: "c", kind: "character", title: "角色", label: "角色1", active: true },
                    { id: "a", nodeId: "a", kind: "audio", title: "声音", label: "音频1", active: true },
                ]}
                onBindingsChange={() => {}}
                theme={theme}
                onConfigChange={() => {}}
            />,
        );
        expect(html).toContain("引用已失效");
        expect(html).not.toContain("试听 removed");
    });
    test("summarizes the effective mode and reference voice source", () => {
        expect(canvasAudioSource({ ...config, audioMode: "auto" }, ["音频1"]).label).toBe("参考音色：音频1");
        expect(canvasAudioSource({ ...config, audioMode: "unified_edit" }, ["音频1", "音频2"]).label).toBe("参考音色：2 段");
        expect(canvasAudioSource({ ...config, audioMode: "tts" }, ["音频1"]).label).toBe("文本朗读");
        expect(canvasAudioSource({ ...config, audioMode: "unified_edit" }, []).label).toBe("配音待选音色");
    });
    test("reference voice mode explains the source and keeps speed & optional Doubao speaker input", () => {
        const html = renderToStaticMarkup(<AudioSettingsPanel config={{ ...config, audioMode: "unified_edit" }} referenceAudioLabels={["音频1"]} theme={theme} onConfigChange={() => {}} />);
        expect(html).toContain("当前使用参考音色");
        expect(html).toContain("音频1");
        expect(html).toContain('aria-label="豆包音色 ID"');
        expect(html).toContain('aria-label="自定义语速"');
        expect(html).toContain('aria-label="音频格式"');
    });
    test("renders Volcengine Ark audio without fake voice list and with WAV + 0.5x~2x speed controls", () => {
        const arkConfig = {
            ...defaultConfig,
            interfaceType: "volcengine-ark-audio",
            model: "seed-audio-1.5",
            audioModel: "seed-audio-1.5",
            channels: [createModelChannel({ id: "ark", models: ["seed-audio-1.5"], interfaceType: "volcengine-ark-audio" })],
            audioVoice: "alloy",
            audioFormat: "flac",
            audioSpeed: "1",
        };
        const html = renderToStaticMarkup(<AudioSettingsPanel config={arkConfig} theme={theme} onConfigChange={() => {}} />);
        expect(html).toContain("火山方舟音频设置");
        expect(html).toContain("火山方舟音频无需指定音色 ID");
        expect(html).toContain("WAV");
        expect(html).not.toContain("FLAC");
        expect(html).not.toContain("Alloy");
        expect(html).toContain('aria-label="自定义语速"');
        expect(html).not.toContain('aria-label="音频生成模式"');
        expect(html).not.toContain('aria-label="声音指令"');
    });
    test("renders OpenAI audio with voice instructions and hides music mode", () => {
        const openaiConfig = {
            ...defaultConfig,
            interfaceType: "openai-audio",
            model: "gpt-4o-mini-tts",
            audioModel: "gpt-4o-mini-tts",
            channels: [createModelChannel({ id: "openai", models: ["gpt-4o-mini-tts"], interfaceType: "openai-audio" })],
            audioMode: "music",
            audioVoice: "alloy",
            audioFormat: "mp3",
            audioSpeed: "1",
        };
        const html = renderToStaticMarkup(<AudioSettingsPanel config={openaiConfig} theme={theme} onConfigChange={() => {}} />);
        expect(html).toContain("OpenAI 语音设置");
        expect(html).toContain('aria-label="声音指令"');
        expect(html).not.toContain("音乐 / 配乐");
    });
    test("renders Doubao voice input and prompt guidance without unsupported controls", () => {
        const html = renderToStaticMarkup(<AudioSettingsPanel config={config} theme={theme} onConfigChange={() => {}} />);
        expect(html).toContain('aria-label="豆包音色 ID"');
        expect(html).toContain("豆包提示词写法");
        expect(html).toContain("@Audio1");
        expect(html).toContain("1x 为正常语速");
        expect(html).not.toContain('aria-label="声音指令"');
    });

    test("keeps explicit empty node voice instead of inheriting global voice", () => {
        const global = { ...config, audioVoice: "global-speaker" };
        const node = { id: "audio", type: CanvasNodeType.Audio, metadata: { audioVoice: "" } } as CanvasNodeData;
        expect(buildNodeConfig(global, node, "audio", { capability: "audio" }).audioVoice).toBe("");
        expect(buildNodeConfig(global, { ...node, metadata: {} }, "audio", { capability: "audio" }).audioVoice).toBe("global-speaker");
        const edited = synchronizeGenerationSpec({ ...node, metadata: { audioVoice: "old-speaker" } }, { audioVoice: "" });
        expect(readNodeGenerationSpec(edited)?.options.audioVoice).toBe("");
        expect(buildNodeConfig(global, edited, "audio", { capability: "audio" }).audioVoice).toBe("");
        expect(specFromConfig("audio", "你好", config).options.audioVoice).toBe("");
    });
});
