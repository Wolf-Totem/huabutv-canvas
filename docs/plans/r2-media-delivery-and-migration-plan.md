# R2 媒体分发与迁移实现说明

## 1. 范围和不变项

本站既有 R2 桶为 `huabutv`，媒体域为 `https://m.huabu.app`，资源仍按其实际存储位置读取。R2 配置独立保存，原阿里 OSS 配置保留。开关和探测参数位于“对象存储”页面。

**不修改现有浏览器文件缓存。** `resource-blob-cache.ts` 的缓存键、容量、有效期、用户隔离、清理和 Blob URL 管理保持原样。本地命中沿用原流程；只有进入现有 `getResourceAccess` 网络获取流程才选择 R2 或服务器。不为测速清空用户缓存，不把浏览器保存成功当作服务端持久化成功。

不迁移数据库、镜像、密钥、证书、日志、备份、插件包和未上传草稿。不全库替换站外任意 URL。阿里邮件与标题初始化属于另外的配置和品牌事项，不能当成此次媒体迁移已验收的功能。

## 2. 对象存储设置

| 参数 | 默认值/范围 | 定义 |
| --- | --- | --- |
| 总开关 | 新安装关闭；迁移验收后开启 | 关闭时沿用原对象存储分发 |
| 自动探测 | 开启 | 关闭后使用固定线路 |
| 固定线路 | R2 / 服务器 | 仅自动探测关闭时生效 |
| R2延迟阈值 | 800ms；100–10000 | HEAD成功且不超过阈值则直连 |
| 探测超时 | 2500ms；大于阈值且不超过30000 | 超时、错误、非成功响应选服务器 |
| 浏览器线路记忆 | 14400秒；60–86400 | sessionStorage只存选路结果，固定到期，访问不续期 |
| 服务器临时文件 | 固定4小时 | 读取不续期，不影响R2正式文件 |
| 服务器容量 | 初始1GiB | 到期/容量清理只影响临时副本 |

线路记忆按站点、用户和策略版本隔离。网络、账号或策略变化使旧结果失效；本地未命中的标准媒体请求在有效期内沿用已选线路，不逐文件重复测速。新页签可以重新探测。HEAD测的是媒体域名响应耗时，不等于整个视频下载速度，不依赖跨域详细Resource Timing。

### 独立R2配置

Bucket、S3 API Endpoint、Region、Access Key ID、Secret、媒体域名、路径前缀和平台地址分别填写。媒体域名不能替代Endpoint。

- 保存：加密独立配置，不切换默认存储。
- 测试：检查ListObjectsV2与主站现有读、写、删连接测试。
- 启用：测试后切换，保留阿里配置。
- 恢复阿里：只切换后续默认写入，不反向迁移现有R2文件。
- Secret留空保留，不在返回JSON中泄露；必须保留.settings-key。

普通存储表单切换供应商也保留独立配置。历史资源仍按不可变存储位置读取，不因默认配置变化指向错误桶。

## 3. R2权限与跨域

服务端密钥需具备目标桶对象列举、读、写、删权限。自定义域名需启用，所有权与SSL状态有效。

配置CORS：Origins为*；Methods为GET/HEAD/PUT/POST/DELETE；Headers为*；暴露ETag、Accept-Ranges、Content-Range、Content-Length、Content-Disposition；预检最大缓存3600秒。公开媒体请求不带主站Cookie。CORS不是匿名写授权；列举、写入、删除仍需服务端密钥，密钥不进入前端或URL。

目标桶不使用Cloudflare生命周期自动删除媒体。原规则私密备份，删除继续由主程序引用检查和删除Outbox控制。实际验收预检、公开GET/HEAD和Range，不能只看控制台开关。

## 4. 请求与删除流程

```text
页面媒体请求
 -> 原浏览器缓存命中：照常使用
 -> 原缓存未命中：资源授权与访问描述
 -> 扩展读取对象存储策略
    -> 关闭：原分发
    -> 开启：读取线路记忆；无结果才HEAD探测R2
       -> R2：直连媒体域名
       -> 服务器：签名relay
          -> 主程序验签、查资源存在且ready、校验实际R2位置
          -> 内部Bearer调用缓存服务
          -> 命中临时块或从R2按需取块
          -> 返回200/206；缓存服务故障回到已授权R2地址
```

仅display/browser-process标准访问描述选路，复制、下载、模型输入保持原合同。直接使用原始/resources/:id/file而未经过前端描述适配的入口仍用原分发。就绪的独立播放/缩略图变体不强套原片缓存；迁移遇到这类变体明确中止，不假报完成。

服务器按4MiB块读取，支持单段/尾段Range。首块成功后才提交成功响应，后续错误中断真实传输。HEAD只返回授权元数据，不下载全片。最多8请求槽位，回源落盘使用保守串行锁，不宣称高并发性能。缓存容器只在Compose内网开放，初始0.5CPU、192MiB内存、1GiB文件额度。

```text
主程序删除 -> 原权限/引用检查 -> 原删除Outbox
 -> 内部/invalidate删除临时块并写4小时删除标记
 -> 按实际位置删除R2对象
 -> 完成；失败保留任务重试
```

已删资源无法凭旧relay签名绕过数据库检查。缓存失效失败不伪报删除成功。4小时只约束临时副本，不自动删除R2或阿里旧源。

## 5. 已迁对象的核对依据

每个 ready 资源单独记录源绑定、文件大小和 SHA-256，目标上传后分别经 S3 API 与媒体域读回。私密源快照落盘后，才以 CAS 更新 provider、endpoint、bucket、storage_setting_id、object_key 和 public_url。旧供应商 ETag 清空；SHA-256 单独用于内容核验。

引用改写只匹配已登记的旧地址，作用于素材、画布、快照、任务、结果、头像和 appearance 等媒体字段。每次改写先记录日志。核对历史对象、域名/CORS/Range 和 relay 冷热路径时使用现有绑定，本轮退役无需触发迁移。

manifest在应用私密media-migrations/<run>/manifest.json，记录copying/verified/switched/failed/conflict。维护命令要求CANVAS_MEDIA_MIGRATION_CONFIRM=backup-verified。可重跑；源变化中止，不覆盖并发变化。CAS后进程退出可按目标绑定恢复状态和引用。

旧源保留。回退时按 manifest 对比、恢复单个资源的绑定及引用。切换后续写入的默认供应商时仍须按已有 R2 文件的实际位置读取；开写后的新数据按唯一手册保护。

## 6. 文件树和主站接入点

```text
backend/cmd/media-cache/main.go
backend/cmd/media-migrate/main.go
backend/internal/mediaextension/{policy.go,cache.go,cache_test.go}
backend/internal/app/{media_extension.go,media_r2_settings.go,media_migration.go,media_extension_test.go}
backend/internal/handler/media_extension.go
backend/internal/service/aliases_media_extension.go
web/src/extensions/media-delivery/{settings.ts,route.ts,storage-controls.tsx,r2-profile-panel.tsx}
web/test/media-delivery-extension.test.ts
scripts/media-extension/{Dockerfile,cloudflare-r2.py,check-r2-permissions.py}
docs/plans/agent-platform-operations.md
```

必要钩子：storage.Settings/OSS请求响应、资源描述relayUrl、删除Outbox失效调用、handler注册、前端resources入口与现有对象存储表单。独立目录不能自动避免官方更新覆盖，升级必须复核接入点、重建扩展后端并发布主站前端。

## 7. 更新规则统一入口

覆盖检查、配置和对象备份、隔离还原、静态卷、发布与回退统一见[画布 APP 定制更新与恢复手册](agent-platform-operations.md)。
