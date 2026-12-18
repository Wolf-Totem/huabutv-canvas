import { describe, expect, test } from "bun:test";
import {
    AUDIO_PROTOCOL_PROFILES,
    audioFormatOptionsForConfig,
    audioMimeType,
    audioProtocolProfileForConfig,
    doubaoAudioVoiceOptions,
    isDoubaoAudioConfig,
    isMiniMaxSpeechConfig,
    isOpenAIAudioConfig,
    isVolcengineArkAudioConfig,
    normalizeAudioFormatForConfig,
    normalizeAudioSpeedForConfig,
    normalizeAudioSpeedValue,
    normalizeAudioVoiceForConfig,
    normalizeAudioVoiceValue,
    resolveAudioModeForConfig,
} from "../src/lib/audio-generation";
import { audioReferenceLimitsForModel, isDoubaoAudioModel, modelCompatibilityError } from "../src/lib/model-selection";
import { creationLibraryDisabledReason } from "../src/pages/create/creation-library";
import { creationFileAccepted, creationUploadAccept } from "../src/pages/create/creation-assets";

const config = (protocol: string) =>
    ({
        provider: "custom",
        model: "models/index-tts",
        audioModel: "models/index-tts",
        apiKey: "",
        baseUrl: "",
        channels: [{ models: ["index-tts"], modelCosts: [], interfaceType: protocol, baseUrl: "", apiKey: "" }],
    }) as any;

describe("audio speed normalization", () => {
    test("uses normal speed for missing or blank values", () => {
        for (const value of ["", "   ", undefined, null, "invalid"]) {
            expect(normalizeAudioSpeedValue(value as any)).toBe("1");
        }
    });

    test("preserves explicit speeds and clamps numeric limits", () => {
        expect(normalizeAudioSpeedValue("0.8")).toBe("0.8");
        expect(normalizeAudioSpeedValue("1")).toBe("1");
        expect(normalizeAudioSpeedValue("1.25")).toBe("1.25");
        expect(normalizeAudioSpeedValue("0")).toBe("0.25");
        expect(normalizeAudioSpeedValue("5")).toBe("4");
    });
});

describe("audio voice protocol handling", () => {
    test("keeps custom voice identifiers for non-OpenAI channels", () => {
        expect(normalizeAudioVoiceValue("voice_001")).toBe("voice_001");
    });

    test("uses provider-specific Doubao defaults instead of OpenAI alloy", () => {
        const doubao = { ...config("doubao-streaming-tts"), model: "seed-audio-1.0", audioModel: "seed-audio-1.0" } as any;
        expect(isDoubaoAudioConfig(doubao)).toBe(true);
        expect(normalizeAudioVoiceForConfig(doubao, "alloy")).toBe("");
    });

    test("lists every official Doubao 1.0 voice in Chinese", () => {
        const values = doubaoAudioVoiceOptions.map((item) => item.value);
        expect(doubaoAudioVoiceOptions).toHaveLength(103);
        expect(new Set(values).size).toBe(values.length);
        expect(values).toContain("zh_female_shuangkuaisisi_moon_bigtts");
        expect(values).toContain("zh_female_yueyunv_mars_bigtts");
        expect(values).toContain("zh_male_qingcang_mars_bigtts");
        expect(values).not.toContain("zh_female_vv_uranus_bigtts");
        expect(values).not.toContain("zh_female_xiaohe_uranus_bigtts");
        expect(doubaoAudioVoiceOptions.every((item) => /[\u4e00-\u9fff]/.test(item.label) && /[\u4e00-\u9fff]/.test(item.scene))).toBe(true);
    });

    test("preserves manually entered official Doubao speaker IDs", () => {
        const doubao = { ...config("doubao-streaming-tts"), model: "seed-audio-1.0", audioModel: "seed-audio-1.0" } as any;
        expect(normalizeAudioVoiceForConfig(doubao, "zh_male_custom_official_speaker")).toBe("zh_male_custom_official_speaker");
    });

    test("registers all 4 built-in audio protocols and removes legacy evolink entries", () => {
        expect(Object.keys(AUDIO_PROTOCOL_PROFILES).sort()).toEqual(["doubao-streaming-tts", "minimax-speech", "openai-audio", "volcengine-ark-audio"]);
    });

    test("handles volcengine-ark-audio separately from doubao-streaming-tts even for seed-audio-1.5", () => {
        const ark = {
            ...config("volcengine-ark-audio"),
            model: "seed-audio-1.5",
            audioModel: "seed-audio-1.5",
            channels: [{ id: "ark", models: ["seed-audio-1.5"], modelCosts: [], interfaceType: "volcengine-ark-audio", baseUrl: "https://ark.cn-beijing.volces.com", apiKey: "" }],
        } as any;
        expect(isVolcengineArkAudioConfig(ark)).toBe(true);
        expect(isDoubaoAudioConfig(ark)).toBe(false);
        expect(isDoubaoAudioModel(ark, "seed-audio-1.5")).toBe(false);
        expect(audioProtocolProfileForConfig(ark).voiceOptions).toHaveLength(0);
        expect(audioFormatOptionsForConfig(ark).map((item) => item.value)).toEqual(["wav", "mp3", "ogg_opus", "pcm"]);
        expect(normalizeAudioFormatForConfig(ark, "flac")).toBe("wav");
        expect(normalizeAudioVoiceForConfig(ark, "alloy")).toBe("");
        expect(normalizeAudioSpeedForConfig(ark, "3")).toBe("2");
        expect(normalizeAudioSpeedForConfig(ark, "0.2")).toBe("0.5");
        expect(resolveAudioModeForConfig(ark, "music", 0)).toBe("unified_edit");
        expect(audioReferenceLimitsForModel(ark, "seed-audio-1.5")).toEqual({ maxImages: 0, maxVideos: 0, maxAudios: 3, allowMixedImageAndAudio: false });
        expect(modelCompatibilityError(ark, "seed-audio-1.5", { capability: "audio", input: { textCount: 1, imageCount: 1, videoCount: 0, audioCount: 0, characterCount: 0 } })).toContain("不支持参考图片");
        expect(modelCompatibilityError(ark, "seed-audio-1.5", { capability: "audio", input: { textCount: 1, imageCount: 0, videoCount: 0, audioCount: 2, characterCount: 0 } })).toBe("");
    });

    test("adapts openai-audio and minimax-speech modes, speeds, instructions and zero-reference limits", () => {
        const openai = {
            ...config("openai-audio"),
            model: "gpt-4o-mini-tts",
            audioModel: "gpt-4o-mini-tts",
            channels: [{ id: "oai", models: ["gpt-4o-mini-tts"], modelCosts: [], interfaceType: "openai-audio", baseUrl: "", apiKey: "" }],
        } as any;
        expect(isOpenAIAudioConfig(openai)).toBe(true);
        expect(audioProtocolProfileForConfig(openai).supportsInstructions).toBe(true);
        expect(resolveAudioModeForConfig(openai, "music", 0)).toBe("tts");
        expect(normalizeAudioSpeedForConfig(openai, "3.5")).toBe("3.5");
        expect(audioReferenceLimitsForModel(openai, "gpt-4o-mini-tts")).toEqual({ maxImages: 0, maxVideos: 0, maxAudios: 0, allowMixedImageAndAudio: false });

        const minimax = {
            ...config("minimax-speech"),
            model: "speech-2.8-hd",
            audioModel: "speech-2.8-hd",
            channels: [{ id: "mm", models: ["speech-2.8-hd"], modelCosts: [], interfaceType: "minimax-speech", baseUrl: "", apiKey: "" }],
        } as any;
        expect(isMiniMaxSpeechConfig(minimax)).toBe(true);
        expect(audioProtocolProfileForConfig(minimax).supportsInstructions).toBe(false);
        expect(resolveAudioModeForConfig(minimax, "music", 0)).toBe("tts");
        expect(normalizeAudioVoiceForConfig(minimax, "alloy")).toBe("male-qn-qingse");
        expect(normalizeAudioVoiceForConfig(minimax, "my_cloned_voice_id")).toBe("my_cloned_voice_id");
        expect(normalizeAudioSpeedForConfig(minimax, "3")).toBe("2");
        expect(audioReferenceLimitsForModel(minimax, "speech-2.8-hd")).toEqual({ maxImages: 0, maxVideos: 0, maxAudios: 0, allowMixedImageAndAudio: false });
    });

    test("enforces protocol-aware audio reference filtering in create library and upload helpers", () => {
        const arkLimits = { maxImages: 0, maxVideos: 0, maxAudios: 3 };
        expect(creationLibraryDisabledReason("audio", "audio", arkLimits)).toBeUndefined();
        expect(creationLibraryDisabledReason("audio", "image", arkLimits)).toBe("当前音频模型不支持参考图片");
        expect(creationLibraryDisabledReason("audio", "video", arkLimits)).toBe("音频创作不支持参考视频");
        expect(creationUploadAccept("audio", arkLimits)).toBe("audio/*");
        expect(creationFileAccepted("audio", { type: "audio/mpeg", name: "a.mp3" }, arkLimits)).toBe(true);
        expect(creationFileAccepted("audio", { type: "image/png", name: "a.png" }, arkLimits)).toBe(false);
        expect(audioMimeType("ogg_opus")).toBe("audio/ogg");
    });
});
