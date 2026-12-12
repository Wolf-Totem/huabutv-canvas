import { Clapperboard, LayoutGrid, ShoppingBag, Sparkles, type LucideIcon } from "lucide-react";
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
    { key: "ecommerce", icon: ShoppingBag },
    { key: "canvas", icon: LayoutGrid },
    { key: "agent", icon: Sparkles },
];

function currentPath() {
    return window.location.pathname + window.location.search;
}

/**
 * 即梦风格双栏圆角登录弹窗（纯 Radix/shadcn 实现，零 AntD）：
 * 左侧沉浸品牌舞台，右侧极简无干扰表单，明暗主题与后台品牌名全动态响应。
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
            <ShadcnDialogContent className="auth-dialog jm-auth-dialog w-[min(980px,calc(100vw-32px))] max-w-none overflow-hidden p-0">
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
    return (
        <aside className="auth-dialog-stage">
            <div className="auth-dialog-brand">
                <BrandLogo className="auth-dialog-brand-logo" alt="" fallback={<span className="auth-dialog-brand-logo auth-dialog-brand-mark" aria-hidden />} />
                <span>{appearance.brandName}</span>
            </div>
            <div className="auth-dialog-stage-copy">
                <p className="auth-dialog-stage-title">{appearance.authHeroTitle}</p>
                <p className="auth-dialog-stage-tagline">{appearance.authHeroDescription || t("auth.panel.tagline")}</p>
            </div>
            <ul className="auth-dialog-features">
                {STAGE_FEATURES.map(({ key, icon: Icon }) => (
                    <li key={key} className="auth-dialog-feature">
                        <span className="auth-dialog-feature-icon">
                            <Icon aria-hidden />
                        </span>
                        <span className="min-w-0">
                            <strong>{t(`auth.panel.features.${key}.title`)}</strong>
                            <small>{t(`auth.panel.features.${key}.description`)}</small>
                        </span>
                    </li>
                ))}
            </ul>
        </aside>
    );
}
