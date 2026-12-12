# 画布 APP（HuabuTV Canvas）

面向 **AI 视觉创作、无限画布编排、短剧全流程制作与多模态 Agent 协作** 的一站式全栈创作平台。

[在线演示（app.huabutv.com）](https://app.huabutv.com) · [GitHub 仓库](https://github.com/Wolf-Totem/huabutv-canvas) · [文档索引](docs/index.md)

---

## 界面预览

### 深色全屏创作工作台
![深色创作工作台](assets/readme/home-dark.jpg)

### 全屏灵感大厅与一键复用
![灵感大厅](assets/readme/discover-gallery.jpg)

### 浅色主题模式
![浅色创作工作台](assets/readme/home-light.jpg)

### 统一登录与账号体系
![登录界面](assets/readme/auth-login.jpg)

---

## 核心功能

### 1. AI 统一创作入口与灵感大厅
- **多模态创作框**：在一个输入框内自由切换「视频 / 图片 / 文本 / Agent」四种模式，支持上传多张参考素材、语音输入、模型选择、画幅与分辨率快捷设置。
- **内置创作技能胶囊**：一键套用人物三视图、分镜九宫格、商品卖点拆解、短剧叙事等高频创作模板。
- **全屏灵感广场**：内置丰富的公开提示词与社区作品流，支持按类型筛选、关键词搜索与一键「做同款」复用到创作框。

### 2. 无限自由画布与 3D 世界引擎
- **节点式自由编排**：在无限画布上自由摆放文本、图片、视频、音频、角色卡、脚本与生成任务节点，支持节点连线互相 `@引用` 上下文。
- **3D 世界引擎预演**：支持 3D 场景搭建、虚拟演员造型与动作、摄影机轨道（推拉摇移、环绕、跟拍、希区柯克变焦）及 Agent 辅助运镜，可导出构图图、白模参考与深度图直接驱动生图/生视频。
- **云端同步与画布分享**：自动保存画布版本，支持生成只读分享链接对外展示作品。

### 3. 短剧制作工作台
- **工业化剧集管理**：按「项目 → 分集 → 镜头段」结构组织制作，全剧自动复用统一的画风、角色卡、场景与道具设定。
- **批量分镜与成片剪辑**：支持批量生成分镜图与视频片段、多版本挑片（Take 管理）、时间轴音画轨道拼接、字幕与导出。

### 4. 图片与视频专业生成工作台
- **参数自适应**：自动读取各模型支持的比例、分辨率档位（1K / 2K / 4K / 480p / 720p / 1080p）、时长、音频开关与水印开关。
- **精准参考控制**：视频支持首帧、尾帧、多参考图与音频参考；图片支持批量多张出图、一键重绘、下载与直接转视频。
- **异步任务中心**：任务进度实时轮询、失败重试、状态筛选与历史批次完整回溯。

### 5. 资产主体库与电商 Agent
- **个人与官方素材库**：集中管理图片、视频、音频与角色卡（含三视图与音色绑定），支持官方素材推荐审核与跨画布复用。
- **电商视觉 Agent**：面向商品主图、卖点拆解、场景换装与广告短片，提供专属知识库、品类模板与多阶段模型编排。

### 6. 技能市场、插件中心与三方智能体 MCP
- **技能与插件生态**：支持在线浏览、安装和可视化编辑自定义创作技能（Prompt / Skill）与工作流插件。
- **远程 MCP 接入（OAuth 2.1 + 专属密钥）**：内置独立 `huabu-mcp` 远程服务，支持 **Trae、Cursor、Claude Code、Codex、Cherry Studio、Antigravity、OpenClaw** 等外部 AI 客户端一键接入，直接调用账号生图、生视频、读写资产库与协作制作短剧，并提供每日积分上限与分钟级频率限流控制。

### 7. 多模型渠道、计费与全功能管理后台
- **灵活渠道与协议引擎**：支持 OpenAI 兼容、Gemini、豆包/火山、可灵、即梦、创无界等多种声明式协议，支持按分辨率/时长/画质分档计价与渠道健康监测。
- **对象存储与加速**：原生支持本地存储、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云与 S3 兼容存储，支持可配置媒体域与临时代理转发。
- **团队协作与支付体系**：支持个人/团队双空间切换、成员与额度管理、兑换码、推广返佣、邮件通知、以及微信/支付宝/易支付/汇付天下等插件化支付扩展。

---

## 项目目录结构

```text
huabutv-canvas/
├── web/                              # 前端工程（React 19 + TypeScript + Vite + Tailwind CSS + shadcn/ui）
│   ├── src/
│   │   ├── components/               # 通用基础组件、布局壳层、画布/3D 预演组件、模型与参数选择器
│   │   ├── extensions/               # 前台扩展模块（如三方智能体远程 MCP 门户）
│   │   ├── pages/
│   │   │   ├── create/               # 首页创作入口、快捷技能与灵感大厅
│   │   │   ├── canvas/               # 无限自由画布工作区
│   │   │   ├── workbench/            # 图片生成台与视频生成台
│   │   │   ├── projects/             # 短剧制作工作台（剧本、角色、分镜、时间轴剪辑）
│   │   │   ├── assets/               # 个人与官方资产库、角色主体管理
│   │   │   ├── ecommerce/            # 电商视觉 Agent 工作区
│   │   │   ├── skills/               # 技能广场与在线代码工作台
│   │   │   ├── plugins/              # 插件中心
│   │   │   ├── tasks/                # 异步生成任务与创作历史
│   │   │   ├── teams/                # 团队空间、成员与共享钱包
│   │   │   ├── settings/             # 个人偏好、模型默认项、自定义渠道与诊断面板
│   │   │   └── admin/                # 后台管理（渠道/模型、协议、支付、用户、存储、流量与系统配置）
│   │   ├── services/                 # API 客户端与下载/上传服务
│   │   ├── stores/                   # Zustand 状态管理（全局配置、用户、主题、画布与任务状态）
│   │   └── styles/                   # 全站设计令牌（Design Tokens）与即梦风统一视觉样式系统
│   └── package.json
├── backend/                          # 后端工程（Go 1.25 + Gin + GORM）
│   ├── cmd/
│   │   ├── server/                   # 主站 HTTP API、WebSocket 与异步任务调度入口
│   │   ├── huabu-mcp/                # 独立远程 MCP 服务（OAuth 2.1 + Bearer Key + 工具路由）
│   │   ├── migrate-schema/           # 数据库结构迁移工具（支持 SQLite / PostgreSQL）
│   │   ├── migrate-sqlite-postgres/  # SQLite → PostgreSQL 数据迁移工具
│   │   ├── media-migrate/            # 媒体文件迁移与校验工具
│   │   └── payment-*/                # 独立支付插件可执行程序（微信 / 支付宝 / 易支付等）
│   ├── agent-runtime/pi/             # 嵌入式 Agent 运行时依赖（Node.js）
│   ├── builtin/                      # 内置默认技能、模板与精选资源
│   ├── extensions/                   # 独立业务扩展（如汇付天下支付插件等）
│   ├── internal/                     # 核心业务分层（handler / app / repository / model / provider / protocol / mcpserver / storage）
│   └── go.mod
├── plugin-packages/                  # 请求协议包与可插拔扩展声明
├── docker/                           # 容器构建与运行辅助配置
├── scripts/                          # 架构守卫检查、构建打包、部署与运维脚本
│   ├── check-arch-guards.mjs         # 前端架构与组件规范自动化守卫
│   ├── mcp-extension/                # 远程 MCP 服务 Docker 与 Nginx 配置样例
│   ├── media-extension/              # Cloudflare R2 与媒体访问校验脚本
│   └── payment-extension/            # 支付插件构建与安装脚本
├── assets/                           # 静态视觉资源与 README 预览截图
│   └── readme/                       # README 展示截图
├── docs/                             # 产品设计文档、架构决策记录（ADR）与运维指南
├── docker-compose.yml                # 本地/通用 Docker Compose 编排文件
├── docker-compose.deploy.yml         # 生产环境镜像部署编排文件
├── Dockerfile                        # 前端生产镜像构建文件
├── nginx.conf                        # Nginx 反向代理参考配置
├── .env.example                      # 环境变量模板
└── VERSION                           # 当前发布版本号
```

---

## 快速开始与部署

### 环境要求

| 组件 | 推荐版本 | 说明 |
| --- | --- | --- |
| Go | `1.25+` | 编译与运行主站后端及远程 MCP 服务 |
| Node.js | `20+` | 运行 Agent Runtime 依赖与构建工具脚本 |
| Bun | `1.2+` | 前端依赖安装、开发服务器与单测运行 |
| Docker & Compose | `24+` | 生产容器化一键部署（推荐） |
| 数据库 | SQLite（默认）或 PostgreSQL 15+ | 小规模开箱即用 SQLite，生产推荐 PostgreSQL + Redis |

---

### 方式一：Docker Compose 一键部署（推荐）

1. **克隆仓库并准备环境变量**

```bash
git clone https://github.com/Wolf-Totem/huabutv-canvas.git
cd huabutv-canvas
cp .env.example .env
```

2. **按需修改 `.env` 中的关键配置**

| 环境变量 | 示例值 | 说明 |
| --- | --- | --- |
| `CANVAS_PUBLIC_BASE_URL` | `https://your-domain.com` | 站点公网访问地址（用于媒体短链与 OAuth 回调） |
| `CANVAS_CORS_ORIGINS` | `https://your-domain.com` | 允许跨域访问的前端域名白名单 |
| `CANVAS_DATABASE_DRIVER` | `sqlite` 或 `postgres` | 数据库驱动类型 |
| `DATABASE_URL` | `postgres://user:pass@postgres:5432/canvas?sslmode=disable` | 使用 PostgreSQL 时的连接串 |
| `REDIS_URL` | `redis://redis:6379/0` | 可选，用于分布式限流与缓存 |
| `CANVAS_REGISTRATION_ENABLED` | `true` / `false` | 是否开放前台公开注册 |
| `CANVAS_MCP_BRIDGE_SECRET` | `至少 32 位随机密钥` | 开启三方智能体远程 MCP 时的内部桥接密钥 |
| `CANVAS_MCP_PUBLIC_BASE_URL` | `https://your-domain.com/mcp-service` | 远程 MCP 服务公网根地址 |
| `CANVAS_MCP_INTERNAL_URL` | `http://huabu-mcp:8095` | 后端访问远程 MCP 容器的内网地址 |

3. **启动服务**

```bash
docker compose up -d --build
```

启动完成后，浏览器访问 `http://localhost:3000` 即可打开画布 APP。

> 如需同时启用「三方智能体远程 MCP」服务，可参考 [`scripts/mcp-extension/docker-compose.mcp.yml`](scripts/mcp-extension/docker-compose.mcp.yml) 与 [`scripts/mcp-extension/nginx-mcp.huabu.app.example.conf`](scripts/mcp-extension/nginx-mcp.huabu.app.example.conf) 挂载 `/mcp-service/` 反向代理，并注意在 Nginx 层屏蔽 `/mcp-service/internal/` 外网访问。

---

### 方式二：本地源码开发运行

1. **安装 Agent Runtime 依赖并启动后端**（端口默认 `:8080`）

```powershell
cd backend/agent-runtime/pi
npm ci
cd ../..

# 指定本地数据目录（自动使用本地 SQLite，不连接线上库）
$env:CANVAS_BACKEND_DATA_DIR = "../.local/canvas-dev"
go run ./cmd/server
```

2. **新开终端启动前端开发服务**（端口默认 `:3000`）

```powershell
cd web
bun install --frozen-lockfile
bun run dev
```

3. **（可选）本地启动远程 MCP 配套服务**（端口默认 `:8095`）

```powershell
cd backend
$env:MCP_ADDR = ":8095"
$env:MCP_PUBLIC_BASE_URL = "http://localhost:8095"
$env:MCP_MAIN_SITE_URL = "http://localhost:8080"
$env:MCP_MAIN_SITE_PUBLIC_URL = "http://localhost:3000"
$env:MCP_BRIDGE_SECRET = "local-dev-secret-change-me"
go run ./cmd/huabu-mcp
```

---

### 首次使用流程

1. **初始化管理员**：首次启动后访问首页并注册/登录管理员账号，系统会自动初始化内置技能、模型预设与基础配置。
2. **配置模型渠道与对象存储**：进入「管理后台 → 渠道与模型」填入你的文本/图片/视频上游 API Key 并开启所需模型；在「存储与媒体」中按需配置本地存储或 Cloudflare R2 / OSS。
3. **开始创作**：
   - 回到 **首页创作台**，直接输入提示词或上传参考图即可快速出图/出视频；
   - 进入 **无限画布** 编排复杂多节点工作流或体验 3D 世界引擎运镜；
   - 进入 **短剧制作** 创建剧集项目，自动沉淀角色造型与分镜成片；
   - 进入 **三方智能体 MCP** 生成专属密钥，把画布能力接入 Trae / Cursor / Claude Code 等外部 AI 工具。

---

## 常用检查与测试命令

```powershell
# 前端架构守卫、代码格式、类型检查与构建
node scripts/check-arch-guards.mjs
cd web
bun run format:check
bun run typecheck
bun run lint
bun run build

# 后端单元测试
cd backend
go test ./internal/mcpserver/...
go test ./internal/...
```

---

## 安全与部署建议

- 请勿将真实 `.env`、API Key、支付私钥、数据库文件或线上备份提交至代码仓库。
- 公网部署务必启用 HTTPS，明确配置 `CANVAS_CORS_ORIGINS` 白名单，并对 `/mcp-service/internal/` 及内部健康接口做好网关隔离。
- 生产环境升级前建议先备份数据库并在隔离环境验证迁移流程。

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源，详情请查阅仓库根目录下的 `LICENSE` 与 `NOTICE` 文件。
