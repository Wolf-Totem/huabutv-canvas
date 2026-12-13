import { doubaoAudioVoiceOptions, doubaoDefaultAudioVoice } from "@/lib/doubao-audio-voices";
import { resolveModelRequestConfig } from "@/stores/use-config-store";
import type { AiConfig } from "@/stores/use-config-store";

export { doubaoAudioVoiceOptions, doubaoDefaultAudioVoice };

export const openAIAudioVoiceOptions = [
    { value: "alloy", label: "Alloy" },
    { value: "ash", label: "Ash" },
    { value: "ballad", label: "Ballad" },
    { value: "coral", label: "Coral" },
    { value: "echo", label: "Echo" },
    { value: "fable", label: "Fable" },
    { value: "nova", label: "Nova" },
    { value: "onyx", label: "Onyx" },
    { value: "sage", label: "Sage" },
    { value: "shimmer", label: "Shimmer" },
    { value: "verse", label: "Verse" },
    { value: "marin", label: "Marin" },
    { value: "cedar", label: "Cedar" },
];

export const miniMaxAudioVoiceOptions = [
    { value: "male-qn-qingse", label: "青涩青年" },
    { value: "male-qn-jingying", label: "精英青年" },
    { value: "male-qn-badao", label: "霸道青年" },
    { value: "male-qn-daxuesheng", label: "青年大学生" },
    { value: "female-shaonv", label: "少女" },
    { value: "female-yujie", label: "御姐" },
    { value: "female-chengshu", label: "成熟女性" },
    { value: "female-tianmei", label: "甜美女性" },
];

export const qwenAudioVoiceOptions = [
    { value: "longanhuan_v3.1", label: "龙安欢 · 女 · 多语种" },
    { value: "xunanchuan_v3.1", label: "许南川 · 男 · 多语种" },
    { value: "anmingyuan_v3.1", label: "安明远 · 男 · 自然旁白" },
    { value: "yuxiaoyun_v3.1", label: "于小云 · 女 · 亲切自然" },
    { value: "huozhuoshi_v3.1", label: "霍拙石 · 男 · 清亮旁白" },
    { value: "longsanshu_v3.1", label: "龙三叔 · 男 · 沉稳有声书" },
];

export const qwenDefaultAudioVoice = "longanhuan_v3.1";

export const doubaoAudioLanguageOptions = [
    { value: "", label: "自动识别" },
    { value: "zh-cn", label: "中文（普通话）" },
    { value: "en", label: "英语" },
    { value: "ja", label: "日语" },
    { value: "es-mx", label: "西班牙语（墨西哥）" },
    { value: "id", label: "印尼语" },
    { value: "pt-br", label: "葡萄牙语（巴西）" },
    { value: "pt", label: "葡萄牙语" },
    { value: "ko", label: "韩语" },
    { value: "it", label: "意大利语" },
    { value: "de", label: "德语" },
    { value: "fr", label: "法语" },
    { value: "th", label: "泰语" },
    { value: "vi", label: "越南语" },
    { value: "ru", label: "俄语" },
    { value: "fil", label: "菲律宾语" },
    { value: "ms", label: "马来语" },
    { value: "ar", label: "阿拉伯语" },
    { value: "pl", label: "波兰语" },
    { value: "tr", label: "土耳其语" },
    { value: "sv", label: "瑞典语" },
    { value: "nl", label: "荷兰语" },
    { value: "no", label: "挪威语" },
    { value: "uk", label: "乌克兰语" },
    { value: "fi", label: "芬兰语" },
    { value: "da", label: "丹麦语" },
    { value: "cs", label: "捷克语" },
    { value: "hu", label: "匈牙利语" },
    { value: "el", label: "希腊语" },
    { value: "ro", label: "罗马尼亚语" },
    { value: "hi", label: "印地语" },
    { value: "es-es", label: "西班牙语（西班牙）" },
];

export const doubaoAudioDialectOptions = [
    { value: "", label: "自动" },
    { value: "beijing", label: "北京话" },
    { value: "dongbei", label: "东北话" },
    { value: "henan", label: "河南话" },
    { value: "shaanxi", label: "陕西话" },
    { value: "shanghai", label: "上海话" },
    { value: "sichuan", label: "四川话" },
    { value: "tianjin", label: "天津话" },
    { value: "yue", label: "粤语" },
];

export const openAIAudioFormatOptions = [
    { value: "mp3", label: "MP3" },
    { value: "wav", label: "WAV" },
    { value: "opus", label: "Opus" },
    { value: "aac", label: "AAC" },
    { value: "flac", label: "FLAC" },
    { value: "pcm", label: "PCM" },
];

export const doubaoAudioFormatOptions = [
    { value: "mp3", label: "MP3" },
    { value: "wav", label: "WAV" },
    { value: "ogg_opus", label: "OGG Opus" },
    { value: "pcm", label: "PCM" },
];

export const miniMaxAudioFormatOptions = [
    { value: "mp3", label: "MP3" },
    { value: "wav", label: "WAV" },
    { value: "flac", label: "FLAC" },
    { value: "pcm", label: "PCM" },
];

export const qwenAudioFormatOptions = openAIAudioFormatOptions.filter((item) => ["mp3", "wav", "opus"].includes(item.value));

export type AudioOptionItem = { value: string; label: string };

export type AudioProtocolProfile = {
    voiceOptions: AudioOptionItem[];
    formatOptions: AudioOptionItem[];
    fixedVoiceLabel?: string;
    normalizeVoice: (normalized: string) => string;
};

const defaultAudioProtocolProfile: AudioProtocolProfile = {
    voiceOptions: openAIAudioVoiceOptions,
    formatOptions: openAIAudioFormatOptions,
    normalizeVoice: (normalized) => (openAIAudioVoiceOptions.some((item) => item.value === normalized) ? normalized : normalized || "alloy"),
};

/**
 * 音频协议能力声明表：按接口协议集中声明可选音色、音频格式与默认值归一化规则，
 * 避免业务函数层层嵌套三元分支，后续接入新音频协议只需追加一条声明。
 */
export const AUDIO_PROTOCOL_PROFILES: Record<string, AudioProtocolProfile> = {
    "doubao-streaming-tts": {
        voiceOptions: doubaoAudioVoiceOptions,
        formatOptions: doubaoAudioFormatOptions,
        normalizeVoice: (normalized) => (!normalized || normalized === "alloy" ? "" : normalized),
    },
    "minimax-speech": {
        voiceOptions: miniMaxAudioVoiceOptions,
        formatOptions: miniMaxAudioFormatOptions,
        normalizeVoice: (normalized) => (normalized && normalized !== "alloy" ? normalized : "male-qn-qingse"),
    },
    "evolink-seed-audio": {
        voiceOptions: [],
        formatOptions: doubaoAudioFormatOptions,
        fixedVoiceLabel: "参考音频 / 提示词",
        normalizeVoice: () => "",
    },
    "evolink-qwen-audio-tts": {
        voiceOptions: qwenAudioVoiceOptions,
        formatOptions: qwenAudioFormatOptions,
        normalizeVoice: (normalized) => {
            if (!normalized || openAIAudioVoiceOptions.some((item) => item.value === normalized) || miniMaxAudioVoiceOptions.some((item) => item.value === normalized) || doubaoAudioVoiceOptions.some((item) => item.value === normalized)) {
                return qwenDefaultAudioVoice;
            }
            return normalized;
        },
    },
};

function resolveAudioInterfaceType(config: AiConfig): string {
    return resolveModelRequestConfig(config, config.model || config.audioModel).interfaceType || "";
}

export function audioProtocolProfileForConfig(config: AiConfig): AudioProtocolProfile {
    return AUDIO_PROTOCOL_PROFILES[resolveAudioInterfaceType(config)] ?? defaultAudioProtocolProfile;
}

export function isDoubaoAudioConfig(config: AiConfig) {
    return resolveAudioInterfaceType(config) === "doubao-streaming-tts";
}

export function isMiniMaxSpeechConfig(config: AiConfig) {
    return resolveAudioInterfaceType(config) === "minimax-speech";
}

export function isEvoLinkSeedAudioConfig(config: AiConfig) {
    return resolveAudioInterfaceType(config) === "evolink-seed-audio";
}

export function isEvoLinkQwenAudioConfig(config: AiConfig) {
    return resolveAudioInterfaceType(config) === "evolink-qwen-audio-tts";
}

export function audioVoiceOptionsForConfig(config: AiConfig) {
    return audioProtocolProfileForConfig(config).voiceOptions;
}

export function audioFormatOptionsForConfig(config: AiConfig) {
    return audioProtocolProfileForConfig(config).formatOptions;
}

export function normalizeAudioVoiceForConfig(config: AiConfig, value: string) {
    const profile = audioProtocolProfileForConfig(config);
    return profile.normalizeVoice(String(value || "").trim());
}

export function normalizeAudioFormatForConfig(config: AiConfig, value: string) {
    const options = audioFormatOptionsForConfig(config);
    return options.some((item) => item.value === value) ? value : "mp3";
}

export function audioVoiceLabelForConfig(config: AiConfig, value: string) {
    const profile = audioProtocolProfileForConfig(config);
    if (profile.fixedVoiceLabel) return profile.fixedVoiceLabel;
    const normalized = profile.normalizeVoice(String(value || "").trim());
    return profile.voiceOptions.find((item) => item.value === normalized)?.label || normalized;
}

export const musicStylePresets = [
    { id: "cinematic", label: "电影配乐", tag: "史诗电影感管弦配乐，情绪层次丰富，画面张力强" },
    { id: "lofi", label: "轻音乐 / Lo-Fi", tag: "温暖治愈轻音乐，柔和钢琴与微弱律动，适合日常氛围" },
    { id: "guofeng", label: "国风古韵", tag: "古筝、笛子与弦乐交织的新国风配乐，意境悠远" },
    { id: "cyber", label: "赛博电子", tag: "未来感合成器与脉冲节拍，科技感十足的电子配乐" },
    { id: "pop", label: "抒情流行", tag: "现代流行编曲，旋律抓耳，吉他与鼓组层次分明" },
    { id: "instrumental", label: "纯音乐无人声", tag: "纯器乐演奏，无人声演唱，适合视频背景配乐" },
] as const;

export function canvasAudioSource(config: AiConfig, referenceLabels: string[]) {
    const mode = config.audioMode === "music" || config.audioMode === "tts" || config.audioMode === "unified_edit" ? config.audioMode : referenceLabels.length ? "unified_edit" : "music";
    if (mode === "music") {
        return { mode, label: referenceLabels.length ? `音乐创作 · 参考 ${referenceLabels.length} 段` : "音乐 / 配乐" };
    }
    if (mode === "unified_edit" && referenceLabels.length) {
        return { mode, label: referenceLabels.length === 1 ? `参考音色：${referenceLabels[0]}` : `参考音色：${referenceLabels.length} 段` };
    }
    const voice = audioVoiceLabelForConfig(config, config.audioVoice);
    return { mode, label: voice ? `音色：${voice}` : mode === "tts" ? "文本朗读" : "配音待选音色" };
}

export function audioFormatLabelForConfig(config: AiConfig, value: string) {
    const normalized = normalizeAudioFormatForConfig(config, value);
    const options = audioFormatOptionsForConfig(config);
    return options.find((item) => item.value === normalized)?.label || normalized;
}

export function normalizeAudioVoiceValue(value: string) {
    const normalized = String(value || "").trim();
    return normalized || "alloy";
}

export function normalizeAudioFormatValue(value: string) {
    return openAIAudioFormatOptions.some((item) => item.value === value) ? value : "mp3";
}

export function normalizeAudioSpeedValue(value: string) {
    if (!String(value ?? "").trim()) return "1";
    const speed = Number(value);
    if (!Number.isFinite(speed)) return "1";
    return String(Math.max(0.25, Math.min(4, Number(speed.toFixed(2)))));
}

export function audioVoiceLabel(value: string) {
    const voice = normalizeAudioVoiceValue(value);
    return openAIAudioVoiceOptions.find((item) => item.value === voice)?.label || voice;
}

export function audioFormatLabel(value: string) {
    const format = normalizeAudioFormatValue(value);
    return openAIAudioFormatOptions.find((item) => item.value === format)?.label || format;
}

export function audioSpeedLabel(value: string) {
    return `${normalizeAudioSpeedValue(value)}x`;
}

export function audioMimeType(format: string) {
    if (format === "wav") return "audio/wav";
    if (format === "opus") return "audio/opus";
    if (format === "aac") return "audio/aac";
    if (format === "flac") return "audio/flac";
    if (format === "pcm") return "audio/pcm";
    return "audio/mpeg";
}
