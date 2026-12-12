# 画布 APP 定制更新与恢复手册

**huabu.app 已于北京时间 2026-12-09 04:48 升级上线 `v1.9.2`（代码提交 `4c277d96`，基于官方 v1.9.2 `ff1211f7`）。** 本手册是本站唯一的操作、更新与恢复依据。维护的业务二开为汇付支付、请求协议和 R2 媒体分发。短剧项目、制作台、分镜制作、画布 AI Agent、独立 `yingce-agent`、MCP 和推广采用主程序实现。

## 退役前盘点与业务影响

| 事项 | 生产盘点与切换条件 |
| --- | --- |
| 代理分销 | 盘点发现 **1 个活动租户**。候选移除申请、独立管理页、租户域名识别、子站公告、代理钱包、返费、分红、提现和运行时建表。切换前由业务方确认该租户及其用户如何收口，核对分站订单、冻结和待提现，备份站点及账本。保存用户 ID、角色、分组、站点归属原列和账户余额，禁止批量改角色、改归属或自动承接为主站用户。 |
| 分镜直导 | **1 份旧直导文档**已关联官方项目和制作记录，含 **1 集、2 段**。私下按 project_id、user_id 核对原文档版本、revision、payload 摘要及关联的项目、制作、集、段、任务和资源。候选移除直导解析、导入、专用页面及 API。官方制作页只展示其支持的数据，原文档单独随库归档。已有对应集段不证明旧导入字段全部可编辑。先在副本验收这 1 个项目，再决定切换。 |
| 视频计费 | 新报价和新订单采用**官方 v1.9.0**。本次只读盘点中，**22 个**仍含 `referenceVideoBillingBasis=generated_only` 的视频模型均已启用，其中 **6 个**开启了参考视频计费并有启用的按秒价档。官方按秒逻辑在该开关生效时将实测参考时长向上取整后加到生成时长。无需写入线上模型 JSON。历史订单使用下单快照。 |
| 成本阶梯 | 线上模型价档使用二开成本阶梯 **0 行**，历史账单使用 **0 行**。移除二开成本阶梯的配置、解析、报价和结算调用，保留官方成本核算及售价格档。库中原列、成本指纹、账单和迁移回执原样归档。若冻结复查发现非零，先核对受影响数据。 |
| 数据库 | 本站仍为 **Schema 120**。本次退役不新增清理迁移，不删历史表列。已退役的模型同步与自定义图片批次也不进入恢复清单。 |

### 视频报价验收口径

以官方标签下的 `backend/internal/app/finance.go:newBillingOrderWithPriceTierAt`、`video_reference_billing.go:referenceVideoUsage.perSecondMillis` 和 `referenceVideoBillingEstimate` 为准。`logical_model_quote.go:QuoteChannelModel/QuoteLogicalModel` 与任务预留应使用相同的计价规则。

- 开启参考计费的按秒模型，有参考视频时使用参考价，计费秒数为生成秒数加上参考总毫秒数向上取整后的秒数。例：生成 5 秒、参考合计 3.2 秒，数量为 9。报价使用已知时长，时长不全时按官方下限 15 秒估算；实际下单由服务端测量，测量失败时显示错误。
- 关闭参考计费或没有参考时，按对应基础价格和生成时长报价。视频 Token 价档沿用官方参考视频估算、开关和对应档价。固定请求计费仍按次。视频处理操作的源视频按官方标记排除重复计时。
- 在副本对照上述 22 个模型中各计费模式、启停状态，重点逐个核对 6 个开启参考计费的模型；用同一组输入比较裸官方基线与候选的新报价、预留和结算。历史订单逐行比较原始快照、币种、金额、数量和流水。调价、重算旧单或重放生产任务均不属于验收。

## 汇付支付

| 源文件和主程序调用点 | 更新时需要核对的合同 |
| --- | --- |
| `backend/extensions/payment-huifu/` 下的 `cmd/`、`cmd/overseas/`、`plugin/manifest.json`、`plugin-overseas/manifest.json`；`backend/extensions/paymentmeta/huifu.go` | 国内包 `official-payment-huifu-jspay@1.0.3`，provider `huifu-aggregate-native`。海外包 `huabu-payment-huifu-overseas@1.0.2`，provider `huabu-huifu-alipay-overseas`。共用正扫、签名、关单、账单代码，品牌由插件声明 `brand:alipay`。 |
| `backend/payment-sdk/types.go` 的 `QueryRequest/CloseRequest`；`backend/internal/app/payment.go` 调 `payment_huifu.go:newPaymentMerchantOrderNo/paymentOrderQuery` | 新单号为 HF + 北京日期 8 位 + 随机 22 位。刷新、用户/后台复查、worker 关单和对账取原单号、创建时间、closing 标记与历史配置。旧单缺乏明确证据时继续查证。 |
| `backend/internal/handler/payment.go:RegisterPaymentRoutes` → `payment_huifu.go:AcceptPaymentNotificationResponse` → 加密通知收件箱 → `payment.go:applyPaymentResult` | 原始通知验签、商户/订单和配置匹配并成功持久化后返回 `RECV_ORD_ID_{req_seq_id}`；重复可信通知返回相同 ACK。入账再核对实收金额、币种和渠道流水，由 `repository/payment.go:CompletePaymentOrder` 幂等履约。旧代理用途未结单须先由旧版本按原用途处理，禁止交给普通充值处理。 |
| `closequery.go:queryClosure/CloseOrder`，宿主 `payment.go:closePaymentOrder` 与 `repository/payment.go:MarkPaymentOrderClosing/RecordPaymentQuery` | 原支付用 `/v3/trade/payment/scanpay/query`。关单及查询用 `/v2/trade/payment/scanpay/close` 和 `closequery`。关单 P 等待、S 且业务成功才确认；空状态继续核实，F 不能代替原支付失败证据。原支付验签确认 P 后才可按条件重试。已支付优先入账，迟到关单不得覆盖 credited。 |
| `trade_bill.go:DownloadTradeBill` → `payment_reconciliation.go:runPaymentReconciliation` → `payment_huifu_bill.go:filterHuifuBillRecords` → `comparePaymentReconciliation` | 请求 `/v2/trade/check/filequery` 的 TRADE_BILL，文件日期为交易次日。校验商户、任务状态、日期与签名，仅匹配任务成功才接受空账单。区分同商户两个渠道，剔除须有历史归属证据，未知订单留作差异。补单用 `paymentRuntimeForOrder` 和 `paymentOrderQuery` 签名查证后走同一入账事务。 |

**海外通路。** 历史配置为 huabua 经国内 18888 CONNECT 访问 `api.huifu.com:443`，账单从 `file.cloudpnr.com:443` 下载，原始文件按 ZIP/CSV 限额解析。保留 TLS 验证和目标限制。历史配置版本 7 使用 `publicBaseUrl=https://huabu.app`、`notifyBaseUrl=https://pay.huabutv.com`；国内插件保留供历史订单使用。实际上线时从后台回读两者启用状态、超时和版本。回调专用入口只转发原 POST、正文、provider/configId 和原始响应；按现网保留主站 SNI、国内其他 8787 通知与证书续期。`scripts/payment-extension/huifu-notify-location.example.conf` 是模板，其示例上游需与现网核对。真实付款、商户通知、日账单分开验收。

**恢复与验证。** 从清理后快照恢复独立支付目录，在新版宿主上述位置逐符号合并。原包、配置版本、运行文件和 `.settings-key` 成套备份；已安装版本恢复已验证的原包字节。同一版本内容变化需另发新版本。确需发布新版时，用 `python scripts/payment-extension/build.py` 分别传入 `--variant domestic` 和 `--variant overseas`，指定不同的 `--output` 目录，各生成六平台包。暂停新支付后按原 provider、配置版本与签名证据排清未结订单，再通过后台插件管理安装；必要时由 `PUT /api/admin/payments/providers/:id/config` 保存原配置供**未来**订单绑定。对比 ConfigDigest、旧配置、启用状态、历史订单和账本。离线 `backend/cmd/huifu-maintenance` 只适用于其校验通过的历史版本和订单，不能绕过生命周期检查。专项测试和商户测试边界见[支付插件合同](../content/docs/plugins/payment-plugin-runtime.mdx)。

商户订单的取消与退款是不同操作。两个插件支持查询及关单，均未实现退款。管理页按返回的实际状态提示，closing 仍可收到付款通知。安装辅助工具 `scripts/payment-extension/install-plugin.py` 校验两组 ID/版本、后台和本地包摘要、注册表属主及 0600 权限，受限备份原包，再使用原插件 API；商户密钥沿用保存接口的保密字段机制。真实商户联调仍需分别记录到账、重复通知和关单竞态。

## 请求协议

- **来源与加载。** `plugin-packages/gway/manifest.json` 的 `contributes.providers` 是显示名、校验、请求、轮询与响应映射的来源，配套说明为 `plugin-packages/gway/README.md` 和 `plugin-packages/gway/docs/interface.md`。内置包为 `plugin-packages/gway.yingce-plugin`。启动时 `backend/internal/app/protocol_plugins.go:bootstrapBuiltInPlugins` 检查包，用 `retainRequestPackage` 归档旧摘要，随后 `reload` 加载；协议解析在 `backend/internal/protocol/package.go` 和 `manifest.go:LoadInstalledProviders`。任务输入由 `backend/internal/app/provider_protocol.go` 调用 `provider_protocol_request.go:protocolRequestFromInput` 转换。
- **包内合同。** `gway@1.2.0`（`gway.yingce-plugin` SHA-256 `ef99eb05933a5942271fe4a55b131e5c36828d68edb2fba6cebecfac8b5f1441`）保留四个 ID：`gway-chat`「新极途 · 文本」、`gway-responses`「创无界 · Responses」（`POST /v1/responses`，默认 `https://api.chuangwujie.com`，OpenAI Responses 对话/多模态/Agent 工具调用）、`gway-image`「创无界图片协议」、`gway-video`「创无界视频协议」。图片生成和编辑向 `/v1/images/generations`、`/v1/images/edits` 提交 JSON，固定 `async: true`、`response_format: "url"`、`n: 1`，编辑按序传公网 HTTPS 参考图，原路径追加任务 ID 轮询，从 `data[].url` 取结果。视频生成和轮询用 `/v1/videos`、`/v1/videos/{id}`，保留 `seconds`、`aspect_ratio`、`references[].type/role/source` 和 `video_url`；旧渠道的专用视频编辑按其单独映射处理。各渠道沿用自己的地址和密钥。 [插件接口说明](../../plugin-packages/gway/docs/interface.md)
- **绑定与恢复。** 从清理后源码取 manifest 和配套说明，另从已校验发行物取相同 SHA-256 的二进制包，核对包根目录的 manifest、启用状态、发行档案和后端实际挂载。生产历史用只读文件覆盖 `/app/plugin-packages/gway.yingce-plugin`；有效挂载优先于镜像。内置包变更须在任务排空后用配套后端启动加载。不能同版换摘要或直接改注册表。回退按原发行物及模型绑定恢复，保留运行中任务的请求快照和旧包。
- **读回验收。** `GET /api/admin/request-protocols` 的 `providerId/version/sha256/manifest/bindings/releases` 来自 `backend/internal/app/request_protocol_management.go:AdminRequestProtocols`。检查选择器及已绑定的图片、视频模型，逐项核对 channelId、modelId、protocolRelease。未固定的绑定跟随当前包，固定旧摘要的发行详情使用旧 manifest 和旧名称；不得为统一显示而批量改绑。覆盖异步提交/原 ID 回查、历史摘要解析与在途任务，无需付费调用。

**启动冲突的历史经验。** v1.8.7.1 曾有 21 个请求包与镜像内同 ID、同版本的包字节不同。下一版重查时只需保留一处旧包差异。这些数量仅是历史记录。每次从候选镜像和完整数据副本重新比对有效包、注册表和归档文件；同版摘要冲突时使用经核对的原字节，或以更高版本另行验证。内置目录缺失还可能使已启用的请求包被标为 withdrawn，所以在隔离后端实际启动后核对当前版本的可选状态和历史版本；数据库 ready 不能覆盖这一检查。

## R2 媒体分发

| 源文件与插入位置 | 行为和恢复依据 |
| --- | --- |
| `backend/internal/handler/api.go:RegisterCanvasAPI` → `handler/media_extension.go:RegisterMediaExtensionRoutes` → `app/media_r2_settings.go:SaveR2Setting/TestR2Setting/ActivateR2Setting/RestoreAliyunSetting` | 管理员在对象存储页保存、测试、激活独立 R2 配置。Secret 留空沿用原值，默认存储切换只影响后续写入，老对象按其资源绑定读取。保留设置密钥、桶、对象前缀、S3 endpoint、媒体域和原阿里配置。历史媒体域 `m.huabu.app`、桶 `huabutv`。 |
| `backend/internal/app/settings.go`、`backend/internal/storage/settings.go` 和 `backend/internal/mediaextension/policy.go`；`web/src/pages/admin/settings/storage-settings-page.tsx` 挂载 `R2ProfilePanel`、`MediaDeliveryControls` | 策略从已存配置读取。默认阈值 800 ms、超时 2500 ms、线路记忆 14400 秒。主站 `web/src/services/api/resources.ts:getResourceAccess` 调 `web/src/extensions/media-delivery/route.ts:routeResourceAccess`，仅为展示类访问选择线路，保留浏览器原媒体缓存、账号隔离和下载/模型输入合同。 |
| `backend/internal/app/resource_access.go` 在已授权描述填 `RelayURL` → `app/media_extension.go:PrepareMediaRelay` → `backend/cmd/media-cache/main.go` / `internal/mediaextension/cache.go` | 中转验证签名、有效期、资源就绪、原片和实际 R2 来源，再用内部 Bearer 请求缓存；内部端口 8090，4 MiB 分块、4 小时有效期，历史配额 1 GiB。Range 越界取 416；中转故障只回到已授权资源分发路径。 |
| `backend/internal/app/resource_delete.go:deleteStoredResourceObject` 调 `invalidateMediaCache`；`backend/cmd/media-migrate/main.go` 调 `app/media_migration.go:RunR2Migration` | 删除沿用引用检查及 outbox，先失效临时块，失败可重试。对象搬迁单独使用私密 manifest、大小/摘要校验及比较后更新（CAS）；保留源对象及引用改写日志。本次退役无需迁桶。 |

**恢复与验证。** 从新快照恢复 mediaextension、媒体命令和前端扩展，在上表调用点三方合并。用原对象绑定读取历史本地、阿里和 R2 素材，分别验证媒体域的 GET、HEAD、OPTIONS、Range 206、CORS 响应和冷热缓存；对隔离样本验证列举/读写删、过期签名、删除失效。保存配置和手动探测不改变默认写入或已记忆线路。S3 测试与公网域名访问分别验收。回退代码/线路策略与回退单个对象绑定分别处理，后者按 manifest 核对版本、引用和摘要。 [R2 数据流与字段](r2-media-delivery-and-migration-plan.md)

R2 权限和域名规则分开备份。历史桶 CORS 允许 GET/HEAD/PUT/POST/DELETE，暴露 ETag、Accept-Ranges、Content-Range、Content-Length、Content-Disposition。写入、列举和删除仍用桶级服务端凭据。遇到自定义域 403，逐项检查域名绑定、Origin、浏览器预检和区域规则，限制改动在媒体主机。区域授权与 S3 凭据分别保存；内部 media-cache 保留专用 token、来源白名单、配额和目录属主。

## 独立远程 MCP 插件服务「三方智能体mcp」（`huabu-mcp` / `mcp.huabu.app`）

| 源文件与主程序调用点 | 行为、安全边界与恢复依据 |
| --- | --- |
| `backend/cmd/huabu-mcp/main.go`、`backend/internal/mcpserver/{config,store,bridge_client,mcp,oauth,portal,server}.go`、`portal_index.html`、`server_test.go` | 完全独立隔离的 Go 单文件容器服务（不依赖 `internal/app` 或主库 PostgreSQL），自带独立 SQLite（`/data/huabu-mcp.db`，零改动主站 Schema 122）。提供 `POST /mcp`（Streamable HTTP JSON-RPC 2.0，共 15 个工具：7 个通用生图/生视频与资产库工具 + 8 个短剧制作工具 `list_dramas`/`get_drama_summary`/`list_drama_cast`/`get_drama_episode`/`create_drama_project`/`update_drama_shot`/`update_drama_segment_prompt`/`generate_drama_segments`）、标准 OAuth 2.1 + PKCE S256 以及内网专用 `/internal/portal/*` 代理接口；浏览器直接访问 `https://mcp.huabu.app/` 自动跳转回画布工作台 `/mcp`。 |
| `backend/internal/handler/api.go:RegisterCanvasAPI` → `handler/mcp_bridge.go:RegisterMCPBridgeRoutes` → `service/aliases_mcp_bridge.go` → `app/mcp_bridge.go` | 主程序唯一后端挂载点为 `api.go` 中的 1 行 `RegisterMCPBridgeRoutes(api, svc)`。未配置 `CANVAS_MCP_BRIDGE_SECRET`（≥24 位）时全部路由默认 404 休眠。提供：1）`GET /api/mcp-bridge/authorize` 供 OAuth 客户端弹窗复用画布登录态签发 60 秒一次性票据；2）`/api/internal/mcp-bridge/*` 仅接受 Docker 内网携带 `X-MCP-Bridge-Secret` 且无 `X-Forwarded-For` 的业务调用；3）`/api/mcp-portal/{me,tokens,tokens/:id}` 校验当前画布登录态后经内网 `CANVAS_MCP_INTERNAL_URL`（默认 `http://huabu-mcp:8095`）代理给独立 `huabu-mcp` 容器，实现画布内嵌界面免二次登录。 |
| `web/src/extensions/third-party-mcp/{mcp-portal-api.ts,mcp-client-guides.ts,third-party-mcp-page.tsx,third-party-mcp.css}`、`web/test/third-party-mcp-extension.test.ts` | 纯前端隔离扩展目录，实现画布工作台内嵌页面「三方智能体mcp」（`/mcp`），100% 沿用画布三层设计 token 与亮暗主题，自动展示当前登录画布账号与积分，提供 Trae/WorkBuddy/Qoder/Cherry Studio/Codex/Claude Code/Cursor/Antigravity/OpenClaw/MCP JSON 一键接入配置、密钥与每日防烧钱限额管理、内置 4 步新手使用教程、15 个工具速查清单、画布与短剧示例提示词及最近 30 条调用记录。宿主仅 3 处极小挂载：`web/src/lib/workspace-route-modules.ts`、`web/src/router.tsx`、`web/src/components/layout/workspace-sidebar-nav.tsx`。 |
| `scripts/mcp-extension/Dockerfile`、`scripts/mcp-extension/docker-compose.mcp.yml`、`scripts/mcp-extension/nginx-mcp.huabu.app.example.conf` | 独立叠加编排启动 `huabu-mcp`（默认端口 `127.0.0.1:8095`，只读根文件系统、256m 内存上限、丢弃全部 Linux capabilities）。边缘 Nginx 为 `https://mcp.huabu.app` 反代至 `127.0.0.1:8095`，同时在主站 `huabu.app` 的 Nginx 显式拦截 `/api/internal/` 返回 `404`。 |

**恢复与验证。** 从 format 2 快照恢复 `backend/cmd/huabu-mcp/`、`backend/internal/mcpserver/`、`scripts/mcp-extension/`、`web/src/extensions/third-party-mcp/`、`web/test/third-party-mcp-extension.test.ts` 与 3 个后端桥接文件，仅在 `backend/internal/handler/api.go` 合并 1 行 `RegisterMCPBridgeRoutes(api, svc)` 并在前端 3 处导航/路由挂载 `/mcp`。专项回归：`cd backend && go test ./internal/mcpserver -v -count=1 && go test ./internal/app -run TestMCPBridge -v -count=1 && go test ./internal/handler -run 'TestMCPBridge|TestRetiredExtensions|TestRegisterCanvasAPI' -v -count=1`；前端：`cd web && bun test test/third-party-mcp-extension.test.ts && ./node_modules/.bin/tsc --noEmit && ./node_modules/.bin/vite build`；容器构建：`docker build -f scripts/mcp-extension/Dockerfile -t huabu-mcp:latest .`。

## 动态品牌化与默认出站 User-Agent

| 源文件与主程序调用点 | 行为、上游合并边界与恢复依据 |
| --- | --- |
| `backend/builtin/embed.go`、`backend/builtin/short-drama-workflow/{SKILL.md,references/*.md}`、`backend/internal/skills/{service,skills_builtin,skills,skills_recommendations,skills_agent,skill_packages_files,skill_writing_reader}.go`、`backend/internal/repository/skills_agent.go`、`backend/internal/app/{service,skills_bridge,appearance}.go` | 将原上游 `backend/builtin/影策短剧制作工作流/` 更名为 `short-drama-workflow/`，内文使用 `{{brandName}}` 占位符；ZIP 归档保持确定性哈希不变，技能域通过 `skills.Service.WithBrandName(service.appearanceBrandName)` 在入库、列表、详情、按行业推荐、Agent 目录、文件预览/源码/下载/检索及写作读取时实时渲染当前后台 `BrandName`；后台 `UpdateAppearance`/`ResetAppearance` 触发 `SyncBuiltinSkillBrand()` 同步数据库检索列而不新建版本。**合并上游时**：若官方修改了 `backend/builtin/影策短剧制作工作流/`，将上游内容合入 `backend/builtin/short-drama-workflow/`（保留 `{{brandName}}` 与 `embed.go` 指向 `short-drama-workflow`），并删除重新出现的 `影策短剧制作工作流/` 目录；同步检查 `skills_seed_test.go` 与 `cloud_agent_storyboard_skill_contract_test.go` 的路径。 |
| `backend/internal/app/protocol_registry.go:brandizePluginView`、`backend/internal/app/{cloud_agent_tools_skills,cloud_agent_channels,agent_workspace_pages.json,drama_export,appearance_canvas}.go`、`backend/internal/auth/{host,libtv_oauth}.go`、`backend/internal/handler/{auth_oidc.go,openapi.yaml}`、`backend/agent-runtime/pi/agent-runtime.mjs`、`backend/internal/mcpserver/mcp.go` | 官方 114 个协议插件清单不逐包改写（避免合并冲突），由 `protocol_registry.go:brandizePluginView` 在 `Plugins()` / `InstallPlugin*()` / `SetPluginEnabled()` 返回视图时动态将 `Author`/`Description`/`Documentation` 中的「影策」替换为 `s.appearanceBrandName()`；其余 OIDC、Agent 技能提示、MCP 工具描述与导出文件名统一读取动态品牌名或中性文案（去除硬编码「影策」「小影」「画布APP」）。 |
| `backend/internal/outbound/outbound.go`（`DefaultOutboundUserAgent`、`FormatOutboundUserAgent`、`EffectiveDefaultOutboundUserAgent`、`SetDefaultOutboundUserAgentResolver`、`ApplyDefaultOutboundHeaders`）、`backend/internal/app/{appearance.go:OutboundUserAgent,outbound_alias.go}`、`backend/internal/service/aliases_funcs.go`、`backend/cmd/server/main.go`、`backend/internal/handler/custom_proxy.go`、`backend/internal/skills/skill_packages_github.go` | 彻底移除 `CanvasViewport/1.0`、`Yingce/1.0` 与 `https://github.com/ddcat-ai/open-ai-canvas`。服务端启动时在 `cmd/server/main.go` 注入 `service.SetDefaultOutboundUserAgentResolver(svc.OutboundUserAgent)`，按 `<品牌标识>/1.0 (+<当前站点首页>)` 动态拼接默认 `User-Agent`：品牌标识优先取自定义 `BrandSlug`（自动把旧默认 `open-ai-canvas` 归一化为 `huabu-app`，纯 ASCII 品牌名可自动识别），首页自动取 `CANVAS_PUBLIC_BASE_URL` 或 `CANVAS_CORS_ORIGINS` 首个有效来源。 |
| `web/index.html`、`web/src/stores/use-appearance-store.ts`（`getAppearanceBrandName`、`selectAppearanceAgentName`、`brandStudioLabel`、`buildDefaultOutboundUserAgent`）、`web/src/components/channel-headers-editor.tsx`、`web/src/pages/admin/channels/channel-website-dialog.tsx`、`web/src/pages/welcome/index.tsx`、`web/src/i18n/messages/areas/{account,canvasA}/*.ts`、`web/src/components/canvas/{canvas-cloud-agent-panel,canvas-script-editor}.tsx`、`web/src/pages/create/creation-workspace-empty.tsx`、`web/src/pages/projects/{project-overview,studio/script-view,studio/segment-dialog}.tsx` | 前端与后端口径一致：`brandStudioLabel` 永不输出 `YINGCE STUDIO` 且兼容旧库 `open-ai-canvas`；`buildDefaultOutboundUserAgent` 自动拼接当前品牌标识与 `window.location.origin`；`ChannelHeadersEditor` 移除写死 `Yingce/1.0`，并在「编辑 API 网站 → 公共请求头」（`channel-website-dialog.tsx`）传入 `allowUserAgent={false}` 隐藏不支持的「添加 User-Agent」按钮；欢迎页首幕读 `brandName`、多语言去 `Yingce`、所有硬编码「小影」改读 `selectAppearanceAgentName`。 |

**恢复与验证。** 以上全部宿主与独立目录路径均已纳入 `scripts/customization/check-update.py` 的 `SOURCE_DIRS` / `HOST_FILES`（format 2 快照自动追踪）。合并上游后按上表逐符号三方合并，并运行专项验证：
- 后端：`cd backend && go test ./internal/outbound ./internal/skills ./internal/mcpserver -count=1 && go test ./internal/app -run 'Appearance|CloudAgentStoryboardSkill|CloudAgentIdentity|PluginsAndBuiltinSkills|PluginView' -count=1 && go test ./internal/handler -run 'OIDC|Appearance|CustomRelay' -count=1`
- 前端：`cd web && bun test test/appearance-bootstrap.test.ts test/welcome-story.test.ts test/canvas-script-editor.test.ts test/workspace-route-loading.test.ts test/site-appearance-and-skins.test.ts`
- 快照守护与残留扫描：`python -m unittest discover -s scripts/customization`；并用 `git grep` 确认 `web/src`、`web/index.html`、`web/public`、`backend/internal`、`backend/cmd`、`backend/builtin` 用户可见文本中零「影策」「小影」「YINGCE STUDIO」「Yingce/1.0」「CanvasViewport/1.0」。

## 快照与升级合并

1. 以旧官方基线、**已经清理并审查的定制树**、新官方标签做三方比较。当前官方基线见页首。快照生成工具使用清理后的 `scripts/customization/check-update.py`；`--root` 指向定制树，`--baseline-ref` 指向其纯官方祖先。输出目录用仓库外的私有新目录。
2. 只接受当前 **format 2**。加载时检查许可路径、原文和补丁摘要。旧 format 1 快照拒绝输入 `check` 和 `restore`；不改格式号、不从旧快照拣选补丁。另审清单和宿主差异，确保没有代理、直导、自定义模型同步、图片批次、旧视频计费或成本阶梯逻辑。格式通过仍须检查共享文件的内容。
3. 下列命令供后续在隔离检出演练使用。环境变量分别指向清理后的定制树、已确认的官方提交、快照新目录、合并候选目录、私密报告路径，以及逐行列出已审阅路径的文本文件。调用的工具始终来自清理后的定制树。

```sh
python "$CLEAN_TREE/scripts/customization/check-update.py" snapshot --root "$CLEAN_TREE" --baseline-ref "$OFFICIAL_REF" --output "$SOURCE_SNAPSHOT"
python "$CLEAN_TREE/scripts/customization/check-update.py" check --root "$CANDIDATE" --snapshot "$SOURCE_SNAPSHOT" --output "$CHECK_REPORT"
python "$CLEAN_TREE/scripts/customization/check-update.py" restore --root "$CANDIDATE" --snapshot "$SOURCE_SNAPSHOT" --files-from "$REVIEWED_FILES"
```

4. `PRESERVED` 表示内容匹配；`MISSING`、`OVERWRITTEN` 仅在确认仍需该差异时列入清单。先运行默认 dry-run，干净副本核对后才加 `--apply`。遇到 `REVIEW` 对照三方按本文符号手工合并。新官方已提供同等行为时用专项回归验收。另核对 `git diff` 对官方基线的所有差异，白名单遗漏不会出现在快照报告中。
5. 在隔离副本实际恢复三项集成，再查状态、二进制插件摘要、退役路由和业务回归。运行 `python -m unittest discover -s scripts/customization` 检查旧快照和退役路径会被拒绝。保存最终候选提交、官方基线、快照清单、差异处置和检查结果。数据库、生产密钥、历史插件包和静态卷另行备份。
6. 使用 `scripts/media-extension/Dockerfile` 或 `scripts/payment-extension/Dockerfile.backend` 叠加到官方后端镜像时，构建上下文要包含同一源码和目标架构的 `yingce-backend`、`migrate-schema`、`migrate-sqlite-postgres` 以及已校验的 `gway.yingce-plugin`。媒体镜像另带 `canvas-media-cache`、`canvas-media-migrate`。按 Dockerfile 注释传入匹配版本的 `BASE_IMAGE` 和已核对的 `GWAY_SHA256`。发布时核对有效镜像或挂载内的协议包以及实际执行的迁移工具。

## 生产备份、封闭旧入口与回退

1. **切换前盘点。** 以 huabua 的有效 Compose、镜像摘要、容器挂载、域名和数据卷为准。分别记录 PostgreSQL 主版本、Redis 队列、主站静态入口、独立 AI Agent、支付插件、请求插件、内部 media-cache 及 Host Updater 状态。保留防纯官方镜像覆盖的部署保护。历史 Compose 或挂载名含 agent 时，按实际服务和用途逐项识别。
2. **备份并试还原。** 留存受限的 PostgreSQL 完整逻辑备份及校验和、角色/权限、后端数据与上传、`.settings-key`、加密配置、`plugin_registry.json`、历史包/运行文件、R2 设置与迁移 manifest、Compose/env、现用镜像摘要、Web 静态卷、Nginx、证书与相关定时任务。保持密钥和目录的属主、权限。先 `pg_restore --list` 核对归档，再实还原至同主版本的隔离 PostgreSQL；仅看列表不足以验证备份。
3. **核对数据。** 迁移命令只指向隔离数据库。运行配套 `migrate-schema up`、`migrate-schema verify` 两轮，核对 120/ready 及每条回执。官方 92 起偏移 +1，由 `database/migrations.go:CurrentSchemaVersion`、`huabuSchemaMigrations` 和 `huabu_legacy_cost_migration.go` 保留本站 92 `model_sync_text_cost_rules`、校验串 `sha256:model-sync-text-cost-rules-v92` 及原 applied_at。按主键逐行比对原列，包括角色/分组、关联、历史文档正文、账本、冻结、付款与模型配置。旧表照原样备份还原，禁用会遗漏扩展历史的选择性 SQLite 转库。另用隔离副本、独立 Redis 和禁止外联的网络验证实际启动，避免 worker 污染数据比对或触发支付/生成。
4. **先封闭退役域名，再移除租户判断。** 从现网登记和边缘配置列出管理域 `agent.huabu.app`、两套通配域、租户具体域、自有 CNAME、`site.huabu.link` 及历史转发域。主站只接明确允许的 Host；在入口对退役和未知 Host/SNI 拒绝或返回 404/410，包括仍命中旧 DNS 缓存的连接。不得交给主站 SPA、登录/注册、管理/API 或重定向到无租户限制的主站。核对证书签发/续期任务不会重建租户 vhost。主站、已用媒体域和国内支付回调分别保留各自专用入口。用真实域名与强制解析分别测试首页、深链接和 API，核对响应正文、跳转和会话 Cookie；只撤 DNS 或只删除前端按钮不足以封闭入口。
5. **冻结和发布门槛。** 取得业务处置和发布确认后，由旧版本停止新写入、排空在途任务、待审批 Agent 运行、代理收支与待处理通知；保留既有订单完成原履约所需入口。核对 worker 无活动租约、各未结状态和关联流水，完成最终冻结备份和还原核对。前述活动租户、文档、财务或域名若仍有未决事项，保持旧版本。候选在本地验证后发布配套 backend、主站 Web、官方 AI Agent 及必要的 media-cache；如使用静态卷，先部署哈希资源、保留旧 chunk，再原子切换主站入口。服务器只使用已验证制品。
6. **回退。** 开写前可回切已验证的旧镜像、静态入口、配套配置与冻结数据，先验证域名访问边界再恢复流量。开写后保留现库、新订单、回调和资源绑定，优先回退兼容程序或做前向修复；不得用旧整库覆盖新写入，也不得让旧租户域因回退落到主站。
7. **去影策品牌化核验。** 每次合入上游或构建生产 `web` / `backend` 镜像前，必须确认 `web/index.html`、`web/public/`、`web/src/`、`backend/internal/` 与 `backend/builtin/` 中用户可见文案已全部去掉「影策」「小影」「YINGCE STUDIO」，优先动态读取后台 `BrandName` / `BrandSlug` / `Canvas.AgentName`（前端 `useAppearanceStore` / `getAppearanceBrandName()` / `selectAppearanceAgentName` / `buildDefaultOutboundUserAgent()` + `localStorage["yingce:brand_name"]` 首屏 0ms 写入 `document.title`，后端 `s.host.BrandName()` / `s.appearanceBrandName()` / `s.OutboundUserAgent()` / `skills.Service.WithBrandName` / `protocol_registry.go:brandizePluginView`）或使用品牌中性表述；内置短剧技能目录 `backend/builtin/short-drama-workflow/` 使用 `{{brandName}}` 动态渲染；服务端与自定义渠道默认 `User-Agent` 动态拼接 `<品牌标识>/1.0 (+<当前站点首页>)`（通过 `CANVAS_PUBLIC_BASE_URL` / `CANVAS_CORS_ORIGINS` 与前端 `window.location.origin` 解析，去除 `Yingce/1.0`、`CanvasViewport/1.0` 与原开源仓库链接）；纯内部包名/存储键名（如 `yingce/backend`、`yingce-agent`、`localforage` key）不改。
8. **用户端模型健康度展示二开。** `backend/internal/app/model_availability.go`（`publicModelAvailability`、`isInsufficientBalanceAvailabilityLog`、`dailyRandomSampleCount`）与 `backend/internal/repository/analytics.go`（`PublicModelAvailabilityLogs`）负责用户端模型选择器展示：排除余额不足失败（402 / `insufficient_*` /「余额不足」）；按北京时间 `00:00` 统计当日有效采样，`≤ 10` 条时返回 10 个全绿点与 `100%` 成功率，`> 10` 条切回当日真实计算；7 天总样本 `< 100` 时按「北京时间日期 + 渠道 + 模型」每日确定性随机一次 `100–500`。管理端 `AdminChannelModelHealth` / `AdminModelHealthLogs` 保持原始真实数据不动。

恢复副本可用下列只读查询核对回执、旧文档与官方制作数据的对应关系。LEFT JOIN 能保留缺少项目或制作记录的旧文档。对比数据库备份时同时保留所有旧表列和按主键排序的行摘要。

```sql
BEGIN TRANSACTION READ ONLY;
SELECT version, name, checksum, applied_at
FROM schema_migrations ORDER BY version;
SELECT count(*) AS active_tenants FROM agent_sites WHERE status = 'active';
SELECT d.project_id, d.revision, p.id IS NOT NULL AS has_project,
       prod.project_id IS NOT NULL AS has_production,
       count(DISTINCT e.id) AS episodes, count(DISTINCT s.id) AS segments
FROM storyboard_direct_documents d
LEFT JOIN projects p ON p.id = d.project_id AND p.user_id = d.user_id
LEFT JOIN drama_productions prod ON prod.project_id = p.id AND prod.user_id = d.user_id
LEFT JOIN drama_episodes e ON e.project_id = prod.project_id
LEFT JOIN drama_segments s ON s.episode_id = e.id AND s.project_id = prod.project_id
GROUP BY d.project_id, d.revision, p.id, prod.project_id;
ROLLBACK;
```

## 验证与发布记录

### 2026-12-12 三方智能体mcp 修复可用积分显示并上线密钥编辑能力

- 发布提交 `c10e54ff`（GitHub Actions CI [#48849972687](https://github.com/Wolf-Totem/huabu-app-canvas/actions/runs/48849972687) 全绿通过）：Schema 维持 **122**，主后端保持 `canvas-backend-retained:1.9.2-92b6fe10` 不动，仅更新独立 `huabu-mcp` 与前端静态产物；修复前端 `MCPAccountInfo` / `MCPUsageRecord` 与后端 JSON 字段对齐（`availableCredits`、`userGroup`、`model`、`chargeCredits`、`errorText`），修复前缀双省略号；扩展 `PATCH /internal/portal/tokens/:id` 支持同时修改密钥名称、每日积分上限与每分钟频率上限（原密钥不变、立即生效）并在 `/mcp` 密钥列表新增「编辑」按钮与 `AppModal` 编辑弹窗。
- 生产制品与验证：`huabu-mcp` 切换至 `huabu-mcp:1.9.2-c10e54ff`（`sha256:dae250b8fc9a8f7efbf834e55759763bf734ba63ca7bb94e0f8ff94f54e762d7`），前端挂载 `/opt/open-ai-canvas/releases/retained-192-c10e54ff/dist`（`index.html` SHA-256 `2be0fac581e9ce1cd88d4391d6c99b513067ffd9df08bd4d212f918dd7e917f8`，Chunk `third-party-mcp-page-BpQit8kH.js` 校验零「影策」/「NovaNova」残留）。上线后 `verify-public.py` **25/25 项全部通过**，MCP 积分/编辑接口与边界专项 **9/9 项全部通过**（7 容器全部 `healthy`）。
- 备份与清理：切换前在途任务为 0，留存完整备份 `/var/backups/huabua-mcp-edit-credits-20261212`（`open_ai_canvas.pg.dump` 286.9MB、校验和 `f71a7f23be01b9ef...`、`huabu-mcp.db`、配置与密钥）；按最多保留 5 份规则删除最旧第 6 份备份 `/var/backups/huabua-model-move-20261211` 及无引用旧发布目录 `retained-192-2366d46a` 与旧镜像 `huabu-mcp:1.9.2-2366d46a`，保留紧邻回退版本 `92b6fe10` 与 `retained-190-1ff6a37b`（Nginx 引用），磁盘剩余 `9.4G`（68%），`nginx -t` 通过。

### 2026-12-12 三方智能体mcp 新增 8 个短剧制作工具与内置新手教程上线

- 发布提交 `92b6fe10`（含 `d9d16a62` 的 SQLite 游标关闭修复，GitHub Actions CI [#48842937713](https://github.com/Wolf-Totem/huabu-app-canvas/actions/runs/48842937713) 全绿通过）：Schema 维持 **122**（零数据库改动）；独立远程 MCP 工具扩充至 **15 个**（原有 7 个通用生图/生视频/资产库工具 + 新增 8 个短剧制作工具 `list_dramas` / `get_drama_summary` / `list_drama_cast` / `get_drama_episode` / `create_drama_project` / `update_drama_shot` / `update_drama_segment_prompt` / `generate_drama_segments`，沿用官方后端权限与计费并纳入每日防烧钱额度护栏）；画布内嵌 `/mcp` 页新增「新手使用教程与工具速查」（4 步上手教程、一键复制免费连通性测试口令、15 个工具速查与计费标注、常见问题与安全、画布+短剧示例提示词）。
- 生产制品与编排：保留 7 容器编排（`docker-compose.deploy.yml:docker-compose.media.yml:docker-compose.mcp.yml`），`backend` 与 `media-cache` 切换至 `canvas-backend-retained:1.9.2-92b6fe10`（`sha256:8f21898df39968e88f5faaf43f6bc8573e5ec0e506ed3b47b6ffb0d645f57b6b`，`gway@1.2.0` 摘要 `ef99eb05...`，切换前 `plugin-conflict.py` 0 冲突 0 缺失）；独立 MCP 切换至 `huabu-mcp:1.9.2-92b6fe10`（`sha256:8eaf053fda349aae27d3aac02adb3e5f80dc74878b2f229974fb34e4ee69348c`）；前端挂载 `/opt/open-ai-canvas/releases/retained-192-92b6fe10/dist`（`index.html` SHA-256 `c757a421eb6a4ea161ab1819688a60a9093fee9da1c70399d5ebe57a64f1c96a`，Chunk `third-party-mcp-page-C0wCKKMo.js` 校验零「影策」与「NovaNova」残留）。
- 备份、清理与公网验收：切换前在途任务为 0，留存完整备份 `/var/backups/huabua-mcp-drama-tutorial-20261212`（含 `open_ai_canvas.pg.dump` 286.9MB 及校验和 `a7d78baca89410b6...`、`huabu-mcp.db`、`.env`、三份 Compose、`.settings-key`、`plugin_registry.json`）。上线后 `verify-public.py` **25/25 项全部通过**，MCP 与短剧桥接安全专项全部通过（7 容器全部 `healthy`、公网 `/api/internal/mcp-bridge/dramas` 返回 `404`、容器内桥接未授权返回 `401`、`huabu-mcp` 含短剧工具、`https://mcp.huabu.app/` 自动 `302` 至 `https://huabu.app/mcp`、`agent.huabu.app` 返回 `410`、Host Updater 与证书定时任务均 `inactive`）。已按最多保留 5 份规则删除最旧第 6 份备份 `/var/backups/huabua-upgrade-192-20261208T202228Z` 及无引用旧目录 `retained-192-f0f52e14`、旧镜像 `f0f52e14`/`d9d16a62`，保留紧邻回退版本 `2366d46a` 与 `retained-190-1ff6a37b`（Nginx 引用），磁盘剩余 `9.7G`（67%），`nginx -t` 通过。

### 2026-12-11 内嵌工作台「三方智能体mcp」（`/mcp`）与独立远程 MCP 服务（`mcp.huabu.app`）上线

- 发布提交 `2366d46a`（GitHub Actions CI [#48814423598](https://github.com/Wolf-Totem/huabu-app-canvas/actions/runs/48814423598) 全绿通过）：Schema 维持 **122**（零数据库改动）；短剧片场完全沿用官方原版（已移除临时分镜表二开及全部相关规则限制）；新增画布工作台左侧导航内嵌页「三方智能体mcp」（`/mcp`，直接复用画布登录态与亮暗主题）及独立隔离容器 `huabu-mcp`（自带独立卷 `huabu-mcp-data` SQLite）。
- 生产容器与编排：`.env` 中 `COMPOSE_FILE=docker-compose.deploy.yml:docker-compose.media.yml:docker-compose.mcp.yml`（7 服务：`backend`、`web`、`media-cache`、`yingce-agent`、`postgres`、`redis`、`huabu-mcp` 全部健康）。后端与 `media-cache` 镜像为 `canvas-backend-retained:1.9.2-2366d46a`（`sha256:6c80b2274ba4e89a3f3c6e7096ef98d856db8926b596a41a65c1e0e8e8dfa9c4`，`gway@1.2.0` 摘要 `ef99eb05...`，切换前 `plugin-conflict.py` 0 冲突 0 缺失）；独立 MCP 镜像为 `huabu-mcp:1.9.2-2366d46a`（`sha256:b4af9df43850e510c02d10db4c0181111f46e3714a13ff12d64da70181744c39`，只读根文件系统、256m 内存、丢弃全部 Linux capabilities）；前端挂载 `/opt/open-ai-canvas/releases/retained-192-2366d46a/dist`（`index.html` SHA-256 `44e617957487cba0c2d9d491a93c63a2838f6e1e5c0957e017034cbfc1abfee7`）。
- 域名与边缘安全：Cloudflare 为 `mcp.huabu.app` 配置直连 `A` 记录指向 `<production-server-ip>`（DNS-only），边缘 Nginx 配置 `/etc/nginx/conf.d/mcp.huabu.app.conf`（复用 `*.huabu.app` 通配证书，严校 Host 与 SNI，反代至 `127.0.0.1:8095`），主站 `edge/state/open/canvas.conf` 拦截 `/api/internal/` 返回 `404`。浏览器直访 `https://mcp.huabu.app/` 自动 `302` 跳回 `https://huabu.app/mcp`，画布内嵌 `/mcp` 通过 `/api/mcp-portal/*` 复用主站登录态经 Docker 内网安全代理到 `http://huabu-mcp:8095/internal/portal/*`。
- 备份、清理与公网验收：切换前在途任务为 0，留存完整备份 `/var/backups/huabua-embedded-mcp-20261211`（含 `canvas.dump` 286.9MB 及校验和、`.env`、三份 Compose、`plugin_registry.json`、`.settings-key`）。上线后 `verify-public.py` **25/25 项全部通过**，`mcp.huabu.app` 与内嵌 `/mcp` 安全边界专项 **18/18 项全部通过**（含 7 容器健康、直访 `mcp.huabu.app` 自动回跳 `huabu.app/mcp`、`/api/mcp-portal/me` 未登录 401、公网 `/api/internal/` 404 与 `/internal/portal/me` 403、Docker 内网连通、OAuth 2.1 发现端点、未授权 `/mcp` 401、`agent.huabu.app` 410）。已按最多保留 5 份规则清理最旧备份 `/var/backups/huabua-retire-190` 及无引用旧发布目录与镜像，磁盘剩余 `9.7G`（67%），保留紧邻回退镜像 `f0f52e14` 与最近 5 份历史备份。

### 2026-12-09 v1.9.2 升级与创无界 Responses 协议上线

- 合并提交 `9c069371`、`54d9f404`、`4c277d96`：合入官方 `v1.9.2`（`ff1211f7`），Schema 升级至 **122**（对应官方 121，保留 92 号回执与 +1 偏移，`yingceExpected=5`）。`gway` 升级至 **`1.2.0`**（`ef99eb05933a5942271fe4a55b131e5c36828d68edb2fba6cebecfac8b5f1441`），新增 `gway-responses`「创无界 · Responses」（`POST /v1/responses`）。
- 生产容器：`canvas-backend-retained:1.9.2-4c277d96`，官方 `open-ai-canvas-web@sha256:1338b55a2a5f0d2b2e0f7d3c0beed42362bdd5d7f4f02e603392ea91a045fead`、官方 `open-ai-canvas-yingce-agent@sha256:0241a98bfcbdbedebbe362d029cb304dd2cb186081142f6bafdd310141e96e29`。生产镜像与 `plugin_registry.json` 移除 63 个未使用的三方/中转协议插件，保留 71 个在用、官方直连、汇付支付与 `gway@1.2.0` 插件，并保留 `minimax-speech@1.0.0` 原包摘要以消除冲突。
- 隔离迁移与公网验收：本地 Docker PostgreSQL 17 实还原 `/var/backups/huabua-upgrade-192-20261208T202228Z/canvas.dump` 并完成两轮 `migrate-schema up/verify`（31 用户、15 渠道、123 渠道模型、3,176 账单、53 支付单、92 号回执完整保留）。上线后 `verify-public.py` 25/25 项全部通过（含 `huabu.app` 静态哈希一致、`www.huabu.app` 跳转、`agent.huabu.app` 与退役路由 410、R2 Range 206/CORS、汇付双插件与 `gway@1.2.0` 启用且无 `withdrawn`、Host Updater `inactive`、`nginx -t`）。服务器备份留存 2 份（`huabua-retire-190`、`huabua-upgrade-192-20261208T202228Z`，符合最多 5 份规则）。

### 2026-12-06 v1.9.0 清理版上线记录

本次发布提交为 `1ff6a37bc1e50c9f7870bf349e154bb530ee053b`。本地 Linux Docker 运行 `bun scripts/verify-before-push.mjs --jobs 5` 共 13 项，失败 0 项，耗时 240.4 秒。主站前端生产构建通过，GitHub CI 的 Web、预演台浏览器测试、Go 测试及双架构支付插件检查通过。源码快照已在纯官方 v1.9.0 副本实际恢复并校验摘要。[CI 运行记录](https://github.com/Wolf-Totem/huabu-app-canvas/actions/runs/47564851588)

| 上线后需要保留的配置或证据 | 2026-12-06 发布实测 |
| --- | --- |
| 发布制品与启动 | huabua 项目目录为 `/opt/open-ai-canvas`。`.env` 的 `COMPOSE_FILE=docker-compose.deploy.yml:docker-compose.media.yml`，启动保留两份编排。后端和 media-cache 镜像为 `canvas-backend-retained:1.9.0-1ff6a37b`，镜像 ID 为 `sha256:d3bfc71e2eea26e32c55b275f25f4271e0a56486bf744365f36bbccd61198979`。前端发布目录为 `releases/retained-190-1ff6a37b/dist`，入口 SHA-256 为 `748fd3e85e0c7290b184b2518a6817cc4ddd7497be3dd96b164a4698b799c2ba`。六项服务健康，Host Updater 停用。 |
| 冻结备份与数据核验 | 受限目录 `/var/backups/huabua-retire-190/frozen-20261205T203550Z/` 含 PostgreSQL 归档、角色、后端与 Web 卷、Redis、配置、证书、镜像及摘要。同版本隔离 PostgreSQL 和拟切换的克隆库分别实还原、各做两轮 `up/verify`。冻结时 188 张表、133,406 行逐行匹配，119 条迁移回执完整，Schema 120。上一生产库为 `canvas_previous_1ff6a37b`。已恢复业务写入，后续修复须保留当前订单和账本。 |
| 代理与旧分镜 | 旧站钱包四项余额均为零，代理付款单已关闭，无待提现。2 个原分站普通用户的角色、分组和历史归属随库保留。原分镜文档归档，副本中登录后读回对应的官方项目、1 集和 2 段。两台服务器的旧管理域、分站域及退役深链接返回 410。 |
| 边缘配置 | huabua 与国内 xiaohe 的 Nginx 受管配置引用各自 `/opt/open-ai-canvas/releases/retained-190-1ff6a37b/edge/state/active/`，保留该目录及其目标。huabua 活动配置为 `open`，xiaohe 为 `retired`。现用主站为 `huabu.app`，`www.huabu.app` 跳转主站。国内主站别名保留跳转，`pay.huabutv.com` 保留支付通知转发。租户签证定时器 `canvas-agent-cert.timer` 已停用。升级前先核对 `nginx -T`、监听、证书续期和源站绑定。线上两端分别验收 228、197 个 HTTP 请求。huabua 实测公网 IPv4，主机未配置 IPv6 回环地址；国内端另验 IPv6 回环。 |
| 计费与协议 | 22 个视频模型带旧配置，6 个实际启用了按秒参考视频计费。在副本登录后逐一报价，生成 5 秒、参考 3.2 秒，6 个模型均计 9 秒。图片 11 个、视频 22 个模型固定当前 `gway@1.1.1`，生产模型和渠道绑定指纹一致，固定历史摘要的绑定数为 0。 |
| 支付与 R2 | 国内汇付包 1.0.3、海外汇付包 1.0.2 的配置指纹与冻结前一致，新订单走海外包。22 条历史失败通知均达到 20 次尝试上限，通知记录均为渠道 F、未支付，原单全部关闭，库内待履约成功单为 0。国内 HTTPS 中转、R2 分段读取 206 和两种跨域预检通过。 |
| 历史 AI Agent 会话 | 10 月 19 日的一条旧版审批使用 v5 执行合同。旧线上镜像和本次镜像均要求 v6，副本上提交审批返回 409。业务方确认原样保存记录，后续在新一轮消息中继续。重启及 SSE 游标重连后检查点一致，重复操作未新增任务、账单或流水。 |
| 发布验收与恢复资料 | 维护门内及开放公网分别 28 项通过。服务器发布目录内的 `verified-clone.json` 与 `edge/state/verified-open.json` 记录实际切换；`operations.md`、`published-recovery.tgz`、`published-check.json` 与 `documentation-commit` 用于下次三方核对。一次性脚本 `switch.py` 固定了本次新旧库名、提交和归档目录，仅用于核查本次操作。 |

```sh
# backend/
go test ./extensions/payment-huifu ./extensions/paymentmeta ./internal/payment ./internal/protocol ./internal/mediaextension -count=1
go test ./internal/app -run 'Huifu|PaymentClose|ClosingHostQuery|MediaR2|MediaRelay|MediaPolicy|MediaMigration|LegacyVideoProfile|PerSecondReference|ReferenceVideo' -count=1
go test ./internal/repository ./cmd/migrate-sqlite-postgres -run 'Historical|Retired|Legacy' -count=1
go test ./internal/handler -run TestRetiredExtensionsAreUnreachableAndHostRoutesRemain -count=1
go test ./internal/database -run 'HuabuSchema|LegacyCostMigration' -count=1
# web/
bun test test/media-delivery-extension.test.ts test/media-probe.test.ts
# 仓库根目录，最终推送前
bun scripts/verify-before-push.mjs
```

后续升级按这些专项用例复验，并记录当次提交、制品和插件摘要、备份还原、域名、数据差异和可用的回退点。本次真实商户收款、付费生成、登录后的浏览器制作交互仍待人工验收。[待验收清单](../content/docs/progress/pending-test.mdx)
