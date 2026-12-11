# AGENTS.md — `huabutv-canvas` 底座架构强制规范

本项目是长期演进的轻量化开源 AI 无限画布与扩展底座，所有代码提交必须严格遵守以下红线：

## 1. 单一 UI 库红线
- 前端唯一允许使用的 UI 体系：**`shadcn/ui (Radix UI)` + `Tailwind CSS v4` + `lucide-react`**。
- **严禁引入** `antd`、`@ant-design/*`、`react-aria-components`、`tldraw`、`streamdown`、`three`、`@ffmpeg/ffmpeg`、`@mediapipe/*` 等重型或竞争 UI 库。
- **严禁**在 CSS 文件中编写 `!important` 样式覆盖战争；全局样式文件保持极简（纯 CSS 变量 + Tailwind v4）。
- 手绘白板仅允许懒加载 **Excalidraw**（仅在用户打开白板节点时按需加载）。

## 2. 唯一全局配置中心红线
- 后端所有可配置项必须注册在 `backend/internal/configcenter/`，通过唯一公开启动接口 `GET /api/v1/config/bootstrap`（支持 ETag/304）和唯一管理接口 `/api/v1/admin/config/:domain` 对外提供。
- 前端只能通过 `web/src/stores/use-global-config-store.ts` 读取全局配置（品牌名、Logo、默认 UA、功能开关、上传上限、画幅/分辨率默认值、积分换算精度、分页默认值、扩展菜单清单）。
- **严禁**在各业务页面新增分散配置接口或硬编码上传字节上限、积分除数、画幅列表与品牌名。

## 3. 不变底座 + 扩展热插拔红线
- 核心底座仅保留 8 个内聚内核包：`configcenter`、`auth`、`billing`、`storage`、`outbound`、`protocol`、`task`、`canvas`、`extension`。
- 后续新业务功能（如垂直行业工作台、外部 AI 工具、第三方集成）原则上不得修改底座核心路由与数据库表结构，必须通过以下 4 种方式扩展：
  1. 声明式 AI 协议包（`protocol-packages/` 或后台热上传）；
  2. 独立进程 RPC 适配器（支付/短信等）；
  3. 后台接口下发 SDUI JSON（表格/表单/工具台/画布节点）；
  4. 独立 Sidecar 服务 + 底座网关 `/api/v1/ext/:extId/*` + 内部总线 `/api/v1/internal/kernel/v1/*` + 沙箱微前端容器。

## 4. 安全与工程红线
- 出站请求强制拦截本机、私网、链路本地、`100.64.0.0/10`（含阿里云元数据 `100.100.100.200`）与 `0.0.0.0/8`；动态拼接 `<品牌标识>/1.0 (+<站点首页>)` User-Agent。
- 所有写入/计费任务必须支持 `IdempotencyKey` 幂等防重；所有后台协程必须带 `defer recover()` 与优雅停机；全站接口默认 `MaxBytesReader`。
- 严禁向仓库提交任何真实密钥、Token、生产数据或构建产物。
