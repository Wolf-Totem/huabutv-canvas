# huabutv-canvas

轻量、开源、可扩展的 AI 无限画布与后台接口驱动应用底座。

## 核心设计理念

- **单一 UI 库**：全站统一 `shadcn/ui (Radix UI)` + `Tailwind CSS v4` + `lucide-react`，零多库打架、零 `!important` 样式覆盖战争。
- **唯一全局配置中心**：所有品牌外观、功能开关、上传限制、默认画幅/分辨率、账务参数、扩展菜单统一走 `GET /api/v1/config/bootstrap`（支持 ETag 304）与 `/api/v1/admin/config/:domain`，前端唯一 `useGlobalConfigStore`，彻底消灭页面分散接口与硬编码。
- **极薄稳定底座 + 后台热扩展**：后端 8 个清晰内核包（`configcenter`、`auth`、`billing`、`storage`、`outbound`、`protocol`、`task`、`canvas`、`extension`），未来新业务优先通过声明式 AI 协议包、SDUI 后台下发界面、进程级 RPC 适配器或独立 Sidecar 扩展热挂载，原则上不动底层底座。
- **极致轻量**：纯 Go 零 CGO 单二进制（SQLite 开发 / PostgreSQL 生产）、画板只保留按需懒加载的 **Excalidraw**、生产整套常驻内存 < 450 MB，2 核 3.5G 云服务器轻松流畅运行。
- **默认安全加固**：出站默认拦截本机/私网/`100.64.0.0/10`（含阿里云元数据）/`0.0.0.0/8`、动态拼接 `<品牌标识>/1.0 (+<站点首页>)` User-Agent、强制 `TrustedProxies` 与 IP/账号双维度限流、强制任务幂等键防重扣费、全站 `recover()` 与优雅停机。

## 快速开始（本地开发）

```bash
# 1. 启动后端（默认 SQLite 零外部依赖）
cd backend
go run ./cmd/server

# 2. 启动前端
cd web
npm install
npm run dev
```

## 开源许可

MIT License，详见 [LICENSE](LICENSE)。
