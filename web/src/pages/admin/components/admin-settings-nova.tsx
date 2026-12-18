import type { ReactNode } from "react";
import { CircleAlert, Loader2, RotateCcw, Save, Search, X } from "lucide-react";

import { cn } from "@/lib/utils";
import { AdminPageFrame } from "./admin-shell";
import "./admin-settings-nova.css";

export type AdminNovaTabItem<T extends string = string> = {
    key: T;
    label: string;
    dirtyCount?: number;
    hasDot?: boolean;
};

/**
 * 画布TV（MaomaoTV）风格后台纯配置页统一操作栏（重置 + 保存更改），固定放在页顶右侧。
 */
export function AdminSettingsActions({
    dirty,
    saving,
    disabled,
    onReset,
    onSave,
    leadingActions,
    resetLabel = "重置",
    saveLabel = "保存更改",
    dirtyHint = "有未保存的更改",
}: {
    dirty: boolean;
    saving: boolean;
    disabled?: boolean;
    onReset: () => void;
    onSave: () => void;
    leadingActions?: ReactNode;
    resetLabel?: string;
    saveLabel?: string;
    dirtyHint?: string;
}) {
    const busy = saving || Boolean(disabled);
    return (
        <div className="admin-nova-actions">
            {dirty && dirtyHint ? <span className="admin-nova-dirty-hint">{dirtyHint}</span> : null}
            {leadingActions}
            <button type="button" className="admin-nova-btn" disabled={!dirty || busy} onClick={onReset}>
                <RotateCcw className="size-3.5" strokeWidth={1.75} aria-hidden="true" />
                {resetLabel}
            </button>
            <button type="button" className="admin-nova-btn is-primary" disabled={!dirty || busy} aria-busy={saving || undefined} onClick={onSave}>
                {saving ? <Loader2 className="size-3.5 animate-spin" strokeWidth={1.75} aria-hidden="true" /> : <Save className="size-3.5" strokeWidth={1.75} aria-hidden="true" />}
                {saveLabel}
            </button>
        </div>
    );
}

/**
 * 画布TV 胶囊分段 Tab 导航条，支持未保存计数徽标、红点提示和右侧搜索框插槽。
 */
export function AdminSettingsTabs<T extends string>({
    items,
    activeKey,
    onChange,
    ariaLabel = "配置分组",
    rightSlot,
}: {
    items: readonly AdminNovaTabItem<T>[];
    activeKey: T;
    onChange: (key: T) => void;
    ariaLabel?: string;
    rightSlot?: ReactNode;
}) {
    return (
        <div className="admin-nova-tabs-bar">
            <div className="admin-nova-tabs-list" role="tablist" aria-label={ariaLabel}>
                {items.map((item) => {
                    const active = item.key === activeKey;
                    return (
                        <button
                            key={item.key}
                            type="button"
                            role="tab"
                            aria-selected={active}
                            data-active={active ? "true" : undefined}
                            className="admin-nova-tab"
                            onClick={() => onChange(item.key)}
                        >
                            <span>{item.label}</span>
                            {item.dirtyCount && item.dirtyCount > 0 ? (
                                <span className="admin-nova-tab-badge" aria-label={`${item.dirtyCount} 项未保存`}>
                                    {item.dirtyCount}
                                </span>
                            ) : item.hasDot ? (
                                <span className="admin-nova-tab-dot" aria-hidden="true" />
                            ) : null}
                        </button>
                    );
                })}
            </div>
            {rightSlot ? <div className="admin-nova-tabs-right">{rightSlot}</div> : null}
        </div>
    );
}

/**
 * 胶囊 Tab 右侧搜索输入框。
 */
export function AdminSettingsSearchInput({
    value,
    onChange,
    placeholder = "搜索配置项…",
    ariaLabel = "搜索配置项",
}: {
    value: string;
    onChange: (next: string) => void;
    placeholder?: string;
    ariaLabel?: string;
}) {
    return (
        <div className="admin-nova-search-wrap">
            <Search className="admin-nova-search-icon" strokeWidth={1.75} aria-hidden="true" />
            <input
                type="search"
                className="admin-nova-search-input"
                value={value}
                onChange={(event) => onChange(event.target.value)}
                placeholder={placeholder}
                aria-label={ariaLabel}
            />
            {value ? (
                <button type="button" className="admin-nova-search-clear" onClick={() => onChange("")} aria-label="清除搜索">
                    <X className="size-3.5" strokeWidth={1.75} aria-hidden="true" />
                </button>
            ) : null}
        </div>
    );
}

/**
 * 画布TV 风格纯配置页外壳：1200px 居中版心 + 页顶左标题/右统一保存 + 胶囊 Tab 导航 + 极细横线正文。
 */
export function AdminSettingsPage({
    title,
    description,
    dirty,
    saving,
    loading,
    loaded,
    loadError,
    onRetry,
    onReset,
    onSave,
    extraActions,
    actionsOverride,
    navigation,
    borderlessTop = false,
    children,
}: {
    title: string;
    description?: ReactNode;
    dirty?: boolean;
    saving?: boolean;
    loading: boolean;
    loaded: boolean;
    loadError?: string;
    onRetry?: () => void;
    onReset?: () => void;
    onSave?: () => void;
    extraActions?: ReactNode;
    actionsOverride?: ReactNode;
    navigation?: ReactNode;
    borderlessTop?: boolean;
    children: ReactNode;
}) {
    const resolvedActions =
        actionsOverride !== undefined
            ? actionsOverride
            : onReset && onSave
              ? (
                    <AdminSettingsActions
                        dirty={Boolean(dirty)}
                        saving={Boolean(saving)}
                        disabled={!loaded || loading}
                        leadingActions={extraActions}
                        onReset={onReset}
                        onSave={onSave}
                    />
                )
              : extraActions;

    return (
        <AdminPageFrame title={title} description={description} scroll actions={resolvedActions}>
            <div className="admin-nova-page">
                {navigation ? <div className="admin-nova-nav">{navigation}</div> : null}
                <div className={cn("admin-nova-body", borderlessTop && "is-borderless-top")}>
                    {loadError ? (
                        <div className="admin-nova-alert" role="alert">
                            <div className="flex items-start gap-2.5">
                                <CircleAlert className="mt-0.5 size-4 shrink-0" strokeWidth={1.75} aria-hidden="true" />
                                <div>
                                    <div className="font-medium">{title}读取失败</div>
                                    <div className="mt-0.5 text-xs opacity-90">{loadError}</div>
                                </div>
                            </div>
                            {onRetry ? (
                                <button type="button" className="admin-nova-btn shrink-0" onClick={onRetry}>
                                    重试
                                </button>
                            ) : null}
                        </div>
                    ) : loading && !loaded ? (
                        <div className="admin-nova-skeleton-stack" role="status" aria-label={`正在读取${title}`}>
                            <div className="admin-nova-skeleton-line" />
                            <div className="admin-nova-skeleton-line" />
                            <div className="admin-nova-skeleton-line" />
                        </div>
                    ) : (
                        children
                    )}
                </div>
            </div>
        </AdminPageFrame>
    );
}

/**
 * 无框极细横线配置行：左侧主标题 + 一行白话说明，右侧主控件，下方可按需展开字段网格。
 */
export function AdminSettingsRow({
    id,
    title,
    description,
    control,
    children,
    className,
}: {
    id?: string;
    title: ReactNode;
    description?: ReactNode;
    control?: ReactNode;
    children?: ReactNode;
    className?: string;
}) {
    return (
        <section id={id} className={cn("admin-nova-row", className)}>
            <div className="admin-nova-row-main">
                <div className="admin-nova-row-copy">
                    <div className="admin-nova-row-title">{title}</div>
                    {description ? <div className="admin-nova-row-desc">{description}</div> : null}
                </div>
                {control ? <div className="admin-nova-row-control">{control}</div> : null}
            </div>
            {children}
        </section>
    );
}

/**
 * 配置小节分组副标题（用于在同一 Tab 内区分 2-3 个子模块）。
 */
export function AdminSettingsGroupTitle({ children }: { children: ReactNode }) {
    return <h2 className="admin-nova-group-title">{children}</h2>;
}

/**
 * 配置行内部字段多列网格（1 / 2 / 3 / 4 列）。
 */
export function AdminSettingsFields({ columns = 2, className, children }: { columns?: 1 | 2 | 3 | 4; className?: string; children: ReactNode }) {
    return (
        <div className={cn("admin-nova-fields", className)} data-columns={columns}>
            {children}
        </div>
    );
}

/**
 * 单个配置字段容器（标签 + 输入控件 + 说明或报错）。
 */
export function AdminSettingsField({
    label,
    htmlFor,
    wide,
    help,
    error,
    className,
    children,
}: {
    label?: ReactNode;
    htmlFor?: string;
    wide?: boolean;
    help?: ReactNode;
    error?: ReactNode;
    className?: string;
    children: ReactNode;
}) {
    return (
        <div className={cn("admin-nova-field", className)} data-wide={wide ? "true" : undefined}>
            {label ? (
                <label htmlFor={htmlFor} className="admin-nova-field-label">
                    {label}
                </label>
            ) : null}
            {children}
            {error ? (
                <p className="admin-nova-field-error" role="alert">
                    {error}
                </p>
            ) : help ? (
                <p className="admin-nova-field-help">{help}</p>
            ) : null}
        </div>
    );
}

/**
 * 白底清爽内嵌单位输入框（对标画布TV：单位浅灰嵌在输入框右侧，不挤占布局）。
 */
export function AdminSettingsUnitInput({
    id,
    value,
    onChange,
    unit,
    placeholder,
    invalid,
    disabled,
    inputMode = "numeric",
}: {
    id?: string;
    value: string;
    onChange: (next: string) => void;
    unit?: string;
    placeholder?: string;
    invalid?: boolean;
    disabled?: boolean;
    inputMode?: "numeric" | "decimal" | "text";
}) {
    const wideUnit = Boolean(unit && unit.length >= 4);
    return (
        <div className="admin-nova-input-wrap">
            <input
                id={id}
                type="text"
                inputMode={inputMode}
                className={cn("admin-nova-input", unit && (wideUnit ? "has-unit-wide" : "has-unit"))}
                value={value}
                placeholder={placeholder}
                aria-invalid={invalid || undefined}
                disabled={disabled}
                onChange={(event) => onChange(event.target.value)}
            />
            {unit ? <span className="admin-nova-input-unit">{unit}</span> : null}
        </div>
    );
}
