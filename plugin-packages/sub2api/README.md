# Sub2API

Sub2API 官方协议插件包，提供以下四种标准接口映射：

- `sub2api-chat`：OpenAI Chat Completions（`POST /v1/chat/completions`）
- `sub2api-responses`：OpenAI Responses（`POST /v1/responses`）
- `sub2api-claude`：Anthropic Messages（`POST /v1/messages`）
- `sub2api-gemini`：Google Gemini（`POST /v1beta/models/{{model}}:generateContent`）

配置渠道时填写自建 Sub2API 服务地址与对应分组签发的 API Key 即可直接调用。
