# 前端 UI 组件规范（唯一体系：shadcn/ui + Radix UI + Lucide）

本目录沉淀全局复用的前端 UI 组件。**从第四期底座重构起，所有新功能与翻新页面一律只使用 `ui/shadcn/` 这一套组件体系，配合 Tailwind CSS v4 语义 token 与 `lucide-react` 图标。**

## 目录分层与现状

| 目录             | 定位                                                                                                                                                      | 规则                                                                                                        |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `ui/shadcn/`     | **唯一现役组件层**（Button / Dialog / Drawer / Input / Tabs / Popover / DropdownMenu / Tooltip / Switch / Checkbox / Alert / Badge / Feedback / Spinner） | 所有前台新代码与页面改造一律从 `@/components/ui/shadcn` 导入                                                |
| `ui/base/`       | **过渡兼容层**（旧页面仍在使用的 Tooltip / Switch / Checkbox / SegmentedControl / Select / IconButton / Kbd / StatusBadge）                               | **禁止新增组件**；内部底层已逐步收口到 Radix UI / 原生语义控件，旧调用方随各业务页翻新逐步迁入 `ui/shadcn/` |
| `ui/product/`    | **过渡模式层**（EmptyState / Callout / AppModal / AppDrawer）                                                                                             | **禁止新增 AntD 包装壳**；正在分批替换为纯 shadcn/Radix 实现                                                |
| `ui/aceternity/` | 少量独立动效组件（仅保留在用件，零引用件已清理）                                                                                                          | 非必要不新增                                                                                                |

## 硬性开发纪律

1. **禁止多套 UI 混写**：前台业务页严禁再引入 `antd`（已被 `scripts/check-arch-guards.mjs` 拦截）。
2. **禁止裸写内联样式与写死色值**：优先使用 `ui/shadcn/` 组件与 CSS 变量（`var(--jm-*)` / `var(--surface-*)` / Tailwind 语义类），禁止新写 `#RRGGBB` 硬编码或无必要的 `!important`。
3. **统一图标库**：业务图标一律使用 `lucide-react`；支付品牌图标复用 `@/components/payment-brand-icons` 的轻量内联 SVG。
4. **已彻底退场的历史依赖**（严禁重新装回 `web/package.json`）：
    - `@ant-design/icons`（已改轻量 SVG）
    - `@ant-design/x`（提示词优化面板已改原生语义组件）
    - `react-aria-components`（Tooltip 已统一收口至 `@radix-ui/react-tooltip`）
    - `idb`（本地运行时密钥库已改零依赖原生 IndexedDB 封装）
    - `tldraw`（白板引擎已统一为 Excalidraw）
