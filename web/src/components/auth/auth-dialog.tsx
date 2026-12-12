import { Clapperboard, LayoutGrid, ShoppingBag, Sparkles, type LucideIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { BrandLogo } from "@/components/brand/brand-logo";
import { ShadcnDialog, ShadcnDialogContent, ShadcnDialogTitle } from "@/components/ui/shadcn";
import { useAuthDialogStore } from "@/stores/use-auth-dialog-store";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";
import { AuthPanel } from "./auth-panel";
import "./auth-dialog.css";

const STAGE_FEATURES: Array<{ key: "drama" | "ecommerce" | "canvas" | "agent"; icon: LucideIcon }> = [
    { key: "drama", icon: Clapperboard },
    { key: "canvas", icon: LayoutGrid },
    { key: "agent", icon: Sparkles },
    { key: "ecommerce", icon: ShoppingBag },
];

const SHOWCASE_FRAMES: ReadonlyArray<{ id: string; src: string; caption: string; ratio: string }> = [
    { id: "cloud", src: "/welcome/spring/1807.webp", caption: "云海远景 · 宽银幕分镜", ratio: "2.39:1" },
    { id: "monolith", src: "/welcome/charge/factory-final.webp", caption: "雾霭巨构 · 概念场景", ratio: "16:9" },
    { id: "portrait", src: "/welcome/charge/character-final.webp", caption: "电影质感 · 角色特写", ratio: "16:9" },
];

function currentPath() {
    return window.location.pathname + window.location.search;
}

/**
 * 影院暗房双栏登录弹窗（纯 Radix/shadcn 实现，零 AntD）：
 * 左侧沉浸式实拍剧照舞台（支持剧照切换与后台海报覆盖），右侧极简克制表单。
 */
export default function AuthDialog({ navigate }: { navigate: (to: string) => void }) {
    const { t } = useTranslation();
    const open = useAuthDialogStore((state) => state.open);
    const view = useAuthDialogStore((state) => state.view);
    const next = useAuthDialogStore((state) => state.next);
    const setView = useAuthDialogStore((state) => state.setView);
    const closeDialog = useAuthDialogStore((state) => state.closeDialog);
    const signedIn = useUserStore((state) => Boolean(state.user));

    // 登录过程中会话切换会重挂整棵应用，这里在提交时捕获 next，不依赖弹窗仍在渲染。
    const finish = () => {
        closeDialog();
        if (next && next !== currentPath()) navigate(next);
    };

    return (
        <ShadcnDialog
            open={open && !signedIn}
            onOpenChange={(nextOpen) => {
                if (!nextOpen) closeDialog();
            }}
        >
            <ShadcnDialogContent className="auth-dialog jm-auth-dialog w-[min(960px,calc(100vw-32px))] max-w-none overflow-hidden p-0">
                <ShadcnDialogTitle className="sr-only">{t("auth.panel.dialogLabel")}</ShadcnDialogTitle>
                <div className="auth-dialog-layout">
                    <AuthDialogStage />
                    <div className="auth-dialog-form">
                        <div className="auth-dialog-form-inner">
                            <AuthPanel variant="dialog" view={view} onViewChange={setView} next={next ?? currentPath()} onAuthenticated={finish} />
                        </div>
                    </div>
                </div>
            </ShadcnDialogContent>
        </ShadcnDialog>
    );
}

function AuthDialogStage() {
    const { t } = useTranslation();
    const appearance = useAppearanceStore((state) => state.appearance);
    const [activeIndex, setActiveIndex] = useState(0);
    const [posterFailed, setPosterFailed] = useState(false);

    useEffect(() => {
        setPosterFailed(false);
    }, [appearance.authVideoPosterUrl]);

    const customPoster = appearance.authVideoPosterUrl && !posterFailed ? appearance.authVideoPosterUrl : "";
    const activeFrame = SHOWCASE_FRAMES[activeIndex] ?? SHOWCASE_FRAMES[0];
    const stageImage = customPoster || activeFrame.src;

    return (
        <aside className="auth-dialog-stage">
            <img
                key={stageImage}
                src={stageImage}
                alt=""
                decoding="async"
                className="auth-dialog-stage-media"
                onError={() => {
                    if (customPoster) setPosterFailed(true);
                }}
            />
            <div aria-hidden className="auth-dialog-stage-scrim" />

            <div className="auth-dialog-stage-top">
                <div className="auth-dialog-brand">
                    <BrandLogo className="auth-dialog-brand-logo" alt="" fallback={<span className="auth-dialog-brand-logo auth-dialog-brand-mark" aria-hidden />} />
                    <span>{appearance.brandName}</span>
                </div>
                {!customPoster ? <span className="auth-dialog-frame-badge">{activeFrame.ratio}</span> : null}
            </div>

            <div className="auth-dialog-stage-bottom">
                <div className="auth-dialog-stage-copy">
                    <p className="auth-dialog-stage-title">{appearance.authHeroTitle}</p>
                    <p className="auth-dialog-stage-tagline">{appearance.authHeroDescription || t("auth.panel.tagline")}</p>
                </div>

                <ul className="auth-dialog-capabilities" aria-label={appearance.brandName}>
                    {STAGE_FEATURES.map(({ key, icon: Icon }) => (
                        <li key={key} className="auth-dialog-capability">
                            <Icon aria-hidden />
                            <span>{t(`auth.panel.features.${key}.title`)}</span>
                        </li>
                    ))}
                </ul>

                {!customPoster ? (
                    <div className="auth-dialog-reel" role="group" aria-label="创作剧照切换">
                        <div className="auth-dialog-reel-thumbs">
                            {SHOWCASE_FRAMES.map((frame, index) => (
                                <button
                                    key={frame.id}
                                    type="button"
                                    className="auth-dialog-reel-thumb"
                                    data-active={index === activeIndex ? "true" : "false"}
                                    onClick={() => setActiveIndex(index)}
                                    aria-label={frame.caption}
                                    aria-pressed={index === activeIndex}
                                >
                                    <img src={frame.src} alt="" decoding="async" />
                                </button>
                            ))}
                        </div>
                        <span className="auth-dialog-reel-caption">{activeFrame.caption}</span>
                    </div>
                ) : null}
            </div>
        </aside>
    );
}
