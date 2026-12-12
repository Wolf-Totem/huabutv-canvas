package app

const (
	upstreamOfficial = "official"
	upstreamRelay    = "relay"
)

func protocolUpstreamKind(pluginID, source string) string {
	if isBuiltInPluginSource(source) {
		switch pluginID {
		case "anthropic-messages", "baidu-qianfan-image", "baidu-video",
			"dashscope-qwen-image", "dashscope-qwen-native", "dashscope-wan-video", "dashscope-wan3-video", "dashscope-wanx-image",
			"deepseek-chat", "doubao-streaming-tts", "google-gemini-generate-content", "google-gemini-image", "google-gemini-veo",
			"gway", "kimi-chat", "kling-image", "kling-v4-official", "kling-video",
			"minimax-h3-image", "minimax-hailuo-video-v2", "minimax-image", "minimax-speech", "minimax-text-native",
			"newapi-chat", "newapi-media-task-v1", "newapi-video-generations-v1",
			"openai-audio", "openai-chat-completions", "openai-images", "openai-responses", "openai-videos",
			"sub2api", "tencent-hunyuan-image", "tencent-hunyuan-video",
			"vertex-gemini", "vertex-imagen", "vertex-veo", "vidu-video",
			"volcengine-ark-agent-plan-seedance", "volcengine-ark-agent-plan-seedream", "volcengine-ark-seedance", "volcengine-ark-seedance-25", "volcengine-ark-seedream",
			"volcengine-jimeng-image", "volcengine-jimeng-video", "volcengine-mediakit", "volcengine-mediakit-depth",
			"xai-grok-chat", "xai-grok-images", "xai-video", "zhipu-cogvideox", "zhipu-cogview", "zhipu-glm-chat":
			return upstreamOfficial
		}
	}
	return upstreamRelay
}
