import { motion, useReducedMotion } from "motion/react";
import { ArrowLeft, Clapperboard, LayoutGrid, Play, ShoppingBag, Sparkles } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link, Navigate, Outlet, useLocation, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";

import { LanguageMenu } from "@/components/layout/language-menu";
import { useShadcnFeedback } from "@/components/ui/shadcn";

import { BrandLogo } from "@/components/brand/brand-logo";
import { SiteComplianceFooter } from "@/components/layout/site-compliance-footer";
import { FullScreenLoader } from "@/components/ui/aceternity/full-screen-loader";
import { useAuthLoginMode } from "@/hooks/use-auth-entry";
import { aceternityMotion } from "@/lib/aceternity-motion";
import { authDialogLanding, authViewFromPath, rememberReferralCode, safeAuthNext } from "@/lib/auth-entry";
import { useAuthDialogStore } from "@/stores/use-auth-dialog-store";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";

const HERO_STILLS: ReadonlyArray<{ id: string; src: string; caption: string; ratio: string }> = [
    { id: "cloud", src: "/welcome/spring/1807.webp", caption: "云海远景 · 宽银幕分镜", ratio: "2.39:1" },
    { id: "monolith", src: "/welcome/charge/factory-final.webp", caption: "雾霭巨构 · 概念场景", ratio: "16:9" },
    { id: "portrait", src: "/welcome/charge/character-final.webp", caption: "电影质感 · 角色特写", ratio: "16:9" },
];

const HERO_CAPABILITIES = [
    { key: "drama" as const, icon: Clapperboard },
    { key: "canvas" as const, icon: LayoutGrid },
    { key: "agent" as const, icon: Sparkles },
    { key: "ecommerce" as const, icon: ShoppingBag },
];

/**
 * /login、/register、/forgot-password 的路由外壳。后台选择弹窗模式时，
 * 直达这些地址（推广链接、Linux.do 回跳、书签）会改为在页面上打开登录弹窗。
 */
export function AuthScene() {
    const mode = useAuthLoginMode();
    const [params] = useSearchParams();
    if (mode === null) return <FullScreenLoader />;
    if (params.get("wechat_register") === "1") return <AuthPageScene />;
    if (mode === "modal") return <AuthDialogRedirect />;
    return <AuthPageScene />;
}

function AuthDialogRedirect() {
    const location = useLocation();
    const [params] = useSearchParams();
    const { message } = useShadcnFeedback();
    const signedIn = useUserStore((state) => Boolean(state.user));
    const next = safeAuthNext(params.get("next"));
    const handled = useRef(false);

    useEffect(() => {
        if (handled.current || signedIn) return;
        handled.current = true;
        rememberReferralCode(params.get("ref"));
        const oauthError = params.get("oauth_error");
        if (oauthError) message.error(oauthError);
        useAuthDialogStore.getState().openDialog(authViewFromPath(location.pathname) ?? "login", next);
    }, [location.pathname, message, next, params, signedIn]);

    return <Navigate to={signedIn ? next : authDialogLanding(next)} replace />;
}

function AuthPageScene() {
    const appearance = useAppearanceStore((state) => state.appearance);
    const theme = useThemeStore((state) => state.theme);
    const reducedMotion = useReducedMotion();
    const { t } = useTranslation();
    const videoRef = useRef<HTMLVideoElement>(null);
    const [manualVideoActive, setManualVideoActive] = useState(false);
    const [videoPlaying, setVideoPlaying] = useState(false);
    const [failedPosterURL, setFailedPosterURL] = useState("");
    const [activeStillIndex, setActiveStillIndex] = useState(0);
    const automaticVideoActive = appearance.authVideoAutoplay && !reducedMotion;
    const videoActive = Boolean(appearance.authVideoUrl && (automaticVideoActive || manualVideoActive));
    const customPosterActive = Boolean(appearance.authVideoPosterUrl && failedPosterURL !== appearance.authVideoPosterUrl);
    const activeStill = HERO_STILLS[activeStillIndex] ?? HERO_STILLS[0];
    const showDefaultGallery = !videoActive && !customPosterActive;
    const brandFallback = <span className="size-8 bg-current" style={{ mask: "url(/logo.svg) center / contain no-repeat", WebkitMask: "url(/logo.svg) center / contain no-repeat" }} />;

    useEffect(() => {
        setManualVideoActive(false);
        setVideoPlaying(false);
    }, [appearance.authVideoUrl, appearance.authVideoAutoplay]);

    const playVideo = () => {
        setManualVideoActive(true);
        requestAnimationFrame(() => {
            void videoRef.current?.play().catch(() => setVideoPlaying(false));
        });
    };

    return (
        <main className="auth-scene h-dvh min-h-0 overflow-y-auto lg:overflow-hidden">
            <div className="grid min-h-full lg:h-full lg:grid-cols-[minmax(0,1.26fr)_minmax(500px,1fr)]">
                <section className="auth-scene-hero relative min-h-[280px] overflow-hidden sm:min-h-[340px] lg:min-h-0" aria-label={t("auth.brandFilm", { brand: appearance.brandName })}>
                    {videoActive && appearance.authVideoUrl ? (
                        <video
                            ref={videoRef}
                            className="absolute inset-0 size-full object-cover"
                            src={appearance.authVideoUrl}
                            poster={appearance.authVideoPosterUrl || undefined}
                            autoPlay
                            muted
                            loop
                            playsInline
                            preload="metadata"
                            onPlay={() => setVideoPlaying(true)}
                            onPause={() => setVideoPlaying(false)}
                        />
                    ) : customPosterActive ? (
                        <img className="absolute inset-0 size-full object-cover" src={appearance.authVideoPosterUrl} alt="" decoding="async" onError={() => setFailedPosterURL(appearance.authVideoPosterUrl)} />
                    ) : (
                        <img key={activeStill.src} className="auth-scene-still absolute inset-0 size-full object-cover" src={activeStill.src} alt="" decoding="async" />
                    )}
                    <div aria-hidden className="auth-scene-hero-overlay absolute inset-0" />
                    <div aria-hidden className="auth-scene-video-blend absolute inset-y-0 right-0 hidden w-[clamp(110px,13vw,220px)] lg:block" />

                    <div className="absolute inset-x-0 top-0 z-10 flex items-center justify-between gap-4 p-5 sm:p-7 lg:p-9">
                        <Link to="/" className="auth-scene-brand inline-flex items-center gap-2.5 text-sm font-semibold drop-shadow-sm transition-opacity hover:opacity-85">
                            <BrandLogo theme={theme} className="size-8 rounded-lg" alt="" fallback={brandFallback} />
                            <span className="text-[15px] tracking-[-0.01em]">{appearance.brandName}</span>
                        </Link>
                        {appearance.authVideoUrl ? (
                            <button
                                type="button"
                                className="auth-scene-hero-control inline-flex items-center gap-2 rounded-full px-3.5 py-2 text-[var(--fs-label)] backdrop-blur-xl transition disabled:cursor-default"
                                onClick={playVideo}
                                disabled={videoPlaying}
                                aria-pressed={videoPlaying}
                            >
                                <Play className="size-3 fill-current" />
                                {videoPlaying ? t("auth.videoPlaying") : t("auth.playVideo")}
                            </button>
                        ) : showDefaultGallery ? (
                            <span className="auth-scene-frame-badge">{activeStill.ratio}</span>
                        ) : null}
                    </div>

                    <motion.div
                        initial={reducedMotion ? false : { opacity: 0, y: 18 }}
                        animate={{ opacity: 1, y: 0 }}
                        transition={{ duration: aceternityMotion.duration.panel, ease: aceternityMotion.easing.enter }}
                        className="absolute inset-x-0 bottom-0 z-10 flex flex-col gap-5 p-6 sm:p-8 lg:p-11"
                    >
                        <div className="max-w-xl">
                            <h1 className="auth-scene-hero-title whitespace-pre-line text-3xl font-semibold leading-[1.18] tracking-[-0.03em] sm:text-4xl lg:text-[46px]">{appearance.authHeroTitle}</h1>
                            {appearance.authHeroDescription ? <p className="auth-scene-hero-muted mt-3.5 max-w-lg whitespace-pre-line text-sm leading-6 sm:text-[15px] sm:leading-7">{appearance.authHeroDescription}</p> : null}
                        </div>

                        <ul className="auth-scene-capabilities" aria-label={appearance.brandName}>
                            {HERO_CAPABILITIES.map(({ key, icon: Icon }) => (
                                <li key={key} className="auth-scene-capability">
                                    <Icon className="size-3.5" aria-hidden />
                                    <span>{t(`auth.panel.features.${key}.title`)}</span>
                                </li>
                            ))}
                        </ul>

                        {showDefaultGallery ? (
                            <div className="auth-scene-reel hidden sm:flex" role="group" aria-label="创作剧照切换">
                                <div className="auth-scene-reel-thumbs">
                                    {HERO_STILLS.map((still, index) => (
                                        <button
                                            key={still.id}
                                            type="button"
                                            className="auth-scene-reel-thumb"
                                            data-active={index === activeStillIndex ? "true" : "false"}
                                            onClick={() => setActiveStillIndex(index)}
                                            aria-label={still.caption}
                                            aria-pressed={index === activeStillIndex}
                                        >
                                            <img src={still.src} alt="" decoding="async" />
                                        </button>
                                    ))}
                                </div>
                                <span className="auth-scene-reel-caption">{activeStill.caption}</span>
                            </div>
                        ) : null}
                    </motion.div>
                </section>

                <section className="auth-scene-form-pane relative flex min-h-[640px] flex-col items-center overflow-y-auto px-4 pt-20 sm:px-8 lg:min-h-0 lg:px-10 lg:pt-20">
                    <div className="absolute right-5 top-5 z-20 flex items-center gap-2 lg:right-8 lg:top-8">
                        <LanguageMenu variant="auth" />
                        <Link to="/" className="auth-scene-return inline-flex h-9 items-center gap-2 rounded-full px-4 text-xs backdrop-blur-xl transition">
                            <ArrowLeft className="size-3.5" />
                            {t("auth.backHome")}
                        </Link>
                    </div>

                    <div className="flex w-full flex-1 items-center justify-center">
                        <motion.div
                            initial={reducedMotion ? false : { opacity: 0, y: 14 }}
                            animate={{ opacity: 1, y: 0 }}
                            layout={!reducedMotion}
                            transition={{ duration: aceternityMotion.duration.panel, ease: aceternityMotion.easing.enter }}
                            className="my-auto w-full max-w-[440px] py-6"
                        >
                            <Outlet />
                        </motion.div>
                    </div>
                    <SiteComplianceFooter variant="auth" className="relative inset-auto w-full shrink-0" />
                </section>
            </div>
        </main>
    );
}
