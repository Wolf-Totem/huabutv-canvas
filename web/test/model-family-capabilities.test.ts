import { describe, expect, test } from "bun:test";
import { videoReferenceMinDurationError, videoReferenceMinDurationMs } from "../src/lib/model-family";
import {
    AUDIO_PROTOCOL_PROFILES,
    audioFormatOptionsForConfig,
    audioVoiceLabelForConfig,
    audioVoiceOptionsForConfig,
    doubaoAudioFormatOptions,
    miniMaxAudioFormatOptions,
    normalizeAudioVoiceForConfig,
    openAIAudioVoiceOptions,
    qwenAudioFormatOptions,
    qwenDefaultAudioVoice,
} from "../src/lib/audio-generation";
import type { AiConfig } from "../src/stores/use-config-store";

function mockAudioConfig(interfaceType: string): AiConfig {
    return {
        model: "test-audio",
        audioModel: "test-audio",
        channels: [
            {
                id: "ch-audio",
                name: "audio",
                baseUrl: "https://api.example.com/v1",
                apiKey: "sk-test",
                interfaceType: interfaceType as AiConfig["channels"][number]["interfaceType"],
                capability: "audio",
                models: ["test-audio"],
            },
        ],
    } as unknown as AiConfig;
}

describe("model-family capability-first helpers", () => {
    test("prefers explicit capability minVideoDurationSeconds over model-name heuristics", () => {
        const generic = { model: "custom-video-model", videoModel: "custom-video-model", baseUrl: "https://api.example.com/v1" };
        expect(videoReferenceMinDurationMs(generic, { minVideoDurationSeconds: 3 })).toBe(3000);
        expect(videoReferenceMinDurationError(generic, 2500, { minVideoDurationSeconds: 3 })).toContain("至少 3 秒");
        expect(videoReferenceMinDurationError(generic, 3500, { minVideoDurationSeconds: 3 })).toBe("");
    });

    test("falls back to Seedance 2s contract only when capability omits minVideoDurationSeconds", () => {
        const seedance = { model: "doubao-seedance-1-5-pro", videoModel: "doubao-seedance-1-5-pro", baseUrl: "https://ark.cn-beijing.volces.com/api/v3" };
        expect(videoReferenceMinDurationMs(seedance)).toBe(2000);
        expect(videoReferenceMinDurationError(seedance, 1500)).toBe("Seedance 参考视频单段至少 2 秒，请扩大截取范围");
        expect(videoReferenceMinDurationError(seedance, [3000, 1200])).toBe("Seedance 参考视频单段至少 2 秒，请扩大截取范围");
        expect(videoReferenceMinDurationError(seedance, [3000, 2200])).toBe("");
        // Explicit capability bound can override the fallback on Seedance as well.
        expect(videoReferenceMinDurationMs(seedance, { minVideoDurationSeconds: 1 })).toBe(1000);
        expect(videoReferenceMinDurationError(seedance, 1500, { minVideoDurationSeconds: 1 })).toBe("");
    });

    test("dispatches audio options & normalization via AUDIO_PROTOCOL_PROFILES table", () => {
        expect(Object.keys(AUDIO_PROTOCOL_PROFILES).sort()).toEqual(["doubao-streaming-tts", "evolink-qwen-audio-tts", "evolink-seed-audio", "minimax-speech"]);

        const seed = mockAudioConfig("evolink-seed-audio");
        expect(audioVoiceOptionsForConfig(seed)).toEqual([]);
        expect(audioFormatOptionsForConfig(seed)).toEqual(doubaoAudioFormatOptions);
        expect(normalizeAudioVoiceForConfig(seed, "alloy")).toBe("");
        expect(audioVoiceLabelForConfig(seed, "alloy")).toBe("参考音频 / 提示词");

        const qwen = mockAudioConfig("evolink-qwen-audio-tts");
        expect(audioFormatOptionsForConfig(qwen)).toEqual(qwenAudioFormatOptions);
        expect(normalizeAudioVoiceForConfig(qwen, "alloy")).toBe(qwenDefaultAudioVoice);

        const minimax = mockAudioConfig("minimax-speech");
        expect(audioFormatOptionsForConfig(minimax)).toEqual(miniMaxAudioFormatOptions);
        expect(normalizeAudioVoiceForConfig(minimax, "alloy")).toBe("male-qn-qingse");

        const openai = mockAudioConfig("openai-audio");
        expect(audioVoiceOptionsForConfig(openai)).toEqual(openAIAudioVoiceOptions);
        expect(normalizeAudioVoiceForConfig(openai, "")).toBe("alloy");
    });
});
