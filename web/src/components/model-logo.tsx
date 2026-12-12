import { lazy, Suspense, useEffect, useState, type ComponentType, type SVGProps } from "react";
import { Cpu } from "lucide-react";

import { cn } from "@/lib/utils";
import { createModelLogoResolver } from "@/lib/model-logo-id";

type LobeIconComponent = ComponentType<SVGProps<SVGSVGElement> & { size?: number | string }>;

// 优先使用品牌原色，缺少彩色版本时使用 Mono。不能使用 eager glob：目录有数百个模块，
// eager 会让每次进入工作区都发起数百个开发模块请求，即使用户从未打开 Logo 选择器。
const iconModules = "Bun" in globalThis ? {} : import.meta.glob("../../node_modules/@lobehub/icons/es/*/components/Mono.js", { import: "default" });
const colorIconModules = "Bun" in globalThis ? {} : import.meta.glob("../../node_modules/@lobehub/icons/es/*/components/Color.js", { import: "default" });
const iconLoaders = Object.fromEntries(
    [...Object.entries(iconModules), ...Object.entries(colorIconModules)]
        .map(([path, loader]) => [path.match(/\/([^/]+)\/components\/(?:Mono|Color)\.js$/)?.[1], loader])
        .filter((entry): entry is [string, () => Promise<LobeIconComponent>] => Boolean(entry[0] && entry[1])),
) as Record<string, () => Promise<LobeIconComponent>>;
const resolveIconId = createModelLogoResolver(Object.keys(iconLoaders));
const iconRegistry = new Map<string, LobeIconComponent>();
const iconLoadPromises = new Map<string, Promise<LobeIconComponent | undefined>>();

export function resolveModelLogoId(rawIcon?: string) {
    return resolveIconId(rawIcon);
}

export function hasModelLogoLoader(id: string) {
    return Boolean(iconLoaders[id]);
}

function loadIcon(icon?: string) {
    if (!icon) return Promise.resolve(undefined);
    const cached = iconRegistry.get(icon);
    if (cached) return Promise.resolve(cached);
    const existing = iconLoadPromises.get(icon);
    if (existing) return existing;
    const loader = iconLoaders[icon];
    if (!loader) return Promise.resolve(undefined);
    const promise = loader()
        .then((module) => {
            const loaded = (module as unknown as { default?: LobeIconComponent }).default || module;
            iconRegistry.set(icon, loaded);
            return loaded;
        })
        .catch(() => undefined);
    iconLoadPromises.set(icon, promise);
    return promise;
}

export function ModelLogo({ icon: rawIcon, size = 18, className }: { icon?: string; size?: number; className?: string }) {
    const icon = resolveIconId(rawIcon);
    const [Icon, setIcon] = useState<LobeIconComponent | undefined>(() => (icon ? iconRegistry.get(icon) : undefined));
    useEffect(() => {
        let cancelled = false;
        setIcon(icon ? iconRegistry.get(icon) : undefined);
        if (!icon || !iconLoaders[icon])
            return () => {
                cancelled = true;
            };
        void loadIcon(icon).then((loaded) => {
            if (!cancelled) setIcon(loaded);
        });
        return () => {
            cancelled = true;
        };
    }, [icon]);
    if (!Icon) return <Cpu className={cn("shrink-0 text-foreground/45", className)} size={size} aria-hidden />;
    return <Icon size={size} className={cn("shrink-0", className)} aria-hidden />;
}

// 完整的 @lobehub/icons toc 目录约 200KB，仅在后台模型图标选择器挂载时按需加载，不拖累前台首屏。
const LazyModelIconPicker = lazy(() => import("@/components/model-icon-picker"));

export function ModelIconPicker({ value, onChange }: { value?: string; onChange?: (value: string) => void }) {
    return (
        <Suspense
            fallback={
                <div className="flex min-h-8 min-w-0 items-center gap-2 rounded-md border border-border bg-background px-2 py-2 text-sm text-muted-foreground">
                    <ModelLogo icon={value} size={18} />
                    <span className="truncate">{value || "选择 Logo"}</span>
                </div>
            }
        >
            <LazyModelIconPicker value={value} onChange={onChange} />
        </Suspense>
    );
}
