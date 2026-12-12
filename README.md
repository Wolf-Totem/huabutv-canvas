# 画布 APP

画布 APP 是面向 AI 图片、视频和短剧创作的工作台，提供无限画布、官方短剧制作台、AI Agent、资产管理和模型渠道。

[主站](https://huabu.app) · [项目仓库](https://github.com/Wolf-Totem/huabu-app-canvas) · [操作与更新手册](docs/plans/agent-platform-operations.md)

## 主要功能

- 无限画布组织文本、图片、视频、音频、世界引擎节点与生成任务，支持节点互相引用和 Agent 操作。
- 世界引擎（内测中）提供 3D 场景、角色动画、摄影机与时间轴，支持推拉摇移、环绕、跟拍、希区柯克变焦及 Agent 辅助运镜，可导出构图截图、白模视频和深度图。
- 官方短剧制作台按项目、分集和镜头段组织制作，复用项目风格、角色、场景、道具和媒体资源。
- 系统渠道可选用新极途文本、创无界图片和创无界视频协议，媒体任务支持异步回查。
- 国内和海外汇付支付插件并存，海外站通过国内支付服务完成回调。
- R2 媒体域名使用 `m.huabu.app`，支持可配置的网络探测和服务器临时转发。

## 项目结构

- `web/`：React、TypeScript、Vite 主站及管理后台。
- `backend/`：Go API、任务、账务、权限及独立扩展模块。
- `yingce-agent/`：生产环境独立 Agent 服务。
- `backend/extensions/payment-huifu/`、`plugin-packages/gway/`：汇付支付实现和请求协议声明。
- `scripts/customization/`：二开快照、覆盖检查与恢复工具。
- `docs/` 收录专题说明和[文档索引](docs/index.md)。

## 本地开发

后端使用 Go 1.25，前端使用 Bun。先安装 Agent runtime 依赖，再启动后端：

```powershell
cd backend/agent-runtime/pi
npm ci
cd ../..
$env:CANVAS_BACKEND_DATA_DIR = "../.local/project-workbench-debug"
go run ./cmd/server
```

另开终端，在仓库根目录启动前端：

```powershell
cd web
bun install --frozen-lockfile
bun run dev
```

本地不设置 `YINGCE_AGENT_URL` 时使用嵌入 Agent；生产使用独立 Agent 容器。不要连接生产数据库进行开发或测试。

## 部署与更新

本项目基于[影策 open-ai-canvas](https://github.com/ddcat-ai/open-ai-canvas)二次开发，保留上游许可和署名。生产更新必须先进行上游差异对比、二开覆盖检查、数据库备份恢复演练和专项验证，再统一发布后端、前端与独立 Agent。直接替换为官方镜像会丢失本项目的二开集成。

本轮候选退役代理分销和分镜直导，只维护汇付支付、请求协议、R2 三项二开。视频新单采用官方 v1.9.0 计费规则，历史数据按本站 Schema 120 保留。生产尚未切换，已有租户、旧项目、计费影响及切换条件见[操作与更新手册](docs/plans/agent-platform-operations.md)。

密钥、生产配置、数据库、上传文件、备份和构建产物不提交到仓库。公网部署需配置 HTTPS、明确的 CORS 白名单、独立数据库权限和受保护的数据目录。

## 许可

遵循 [MIT License](LICENSE)，并保留仓库中的原作者署名及第三方许可文件。
