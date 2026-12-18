import { ChevronRight, Coins, Gift, LogOut, RefreshCw, Settings, ShieldCheck } from "lucide-react";
import { Link } from "react-router";
import { useTranslation } from "react-i18next";
import { ShadcnButton } from "@/components/ui/shadcn";
import { currentLocale } from "@/i18n";
import { useWalletBalance } from "@/hooks/use-wallet-balance";
import { useWorkspaceLogout } from "@/hooks/use-workspace-logout";
import { useUserStore } from "@/stores/use-user-store";
import { UserAvatar } from "./user-avatar";
import { UserGroupAvatarRing, UserGroupBadge } from "./user-group-badge";
import "./workspace-account-card.css";

/** 同一账户卡片用于顶部和侧栏；余额与退出均复用真实服务。 */
export function WorkspaceAccountCard({ onWallet, onNavigate, onSpaceCredits }: { onWallet: () => void; onNavigate: () => void; onSpaceCredits?: () => void }) {
    const user = useUserStore((state) => state.user);
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
    const onlinePaymentEnabled = useUserStore((state) => state.features.onlinePaymentEnabled);
    const redeemShopEnabled = useUserStore((state) => state.features.redeemShopEnabled);
    const referralAvailable = useUserStore((state) => state.referralAvailable);
    const { availableMicrocredits, account, refreshing, refresh } = useWalletBalance(user?.id, creditsEnabled);
    const { handleLogout, loggingOut } = useWorkspaceLogout();
    const { t } = useTranslation();
    if (!user) return null;
    const name = user.displayName || user.username;
    const accountLabel = user.email || `@${user.username}`;
    const formatCompact = (value: number) => (value / 1_000_000).toLocaleString(currentLocale(), { maximumFractionDigits: 2 });
    const balance = availableMicrocredits === null ? null : formatCompact(availableMicrocredits);
    const loadingBalance = balance === null && refreshing;
    const poolParts: string[] = [];
    if (account && ((account.imageAvailableMicrocredits || 0) > 0 || (account.videoAvailableMicrocredits || 0) > 0)) {
        poolParts.push(`通用 ${formatCompact(account.availableMicrocredits)}`);
        if ((account.imageAvailableMicrocredits || 0) > 0) poolParts.push(`图片 ${formatCompact(account.imageAvailableMicrocredits || 0)}`);
        if ((account.videoAvailableMicrocredits || 0) > 0) poolParts.push(`视频 ${formatCompact(account.videoAvailableMicrocredits || 0)}`);
    }

    return (
        <section className="workspace-account-card" aria-label={t("shell.account.region")}>
            <header className="workspace-account-card-identity">
                <UserGroupAvatarRing>
                    <UserAvatar user={user} className="workspace-account-card-avatar" />
                </UserGroupAvatarRing>
                <div className="workspace-account-card-copy">
                    <div className="workspace-account-card-name">
                        <strong title={name}>{name}</strong>
                        <UserGroupBadge />
                    </div>
                    <span className="workspace-account-card-meta" title={accountLabel}>
                        {accountLabel}
                    </span>
                </div>
            </header>
            {creditsEnabled ? (
                <div className="workspace-account-card-wallet">
                    <span className="workspace-account-card-wallet-label">{t("shell.account.availableCredits")}</span>
                    <button type="button" disabled={loadingBalance} aria-busy={loadingBalance} onClick={balance === null ? () => void refresh() : onWallet}>
                        <span className="workspace-account-card-wallet-icon">
                            <Coins aria-hidden />
                        </span>
                        <span className="workspace-account-card-copy">
                            <strong className="workspace-account-card-balance">{balance ?? "—"}</strong>
                            <span className="workspace-account-card-meta">
                                {balance === null ? t("shell.account.refreshBalance") : poolParts.length ? poolParts.join(" · ") : onlinePaymentEnabled ? t("shell.account.topup") : redeemShopEnabled ? "前往发卡购买" : t("account.wallet.tabRedeem")}
                            </span>
                        </span>
                        {balance === null ? <RefreshCw aria-hidden className={refreshing ? "motion-safe:animate-spin" : undefined} /> : <ChevronRight aria-hidden />}
                    </button>
                    {onSpaceCredits ? (
                        <button type="button" className="workspace-topbar-account-space-credits" onClick={onSpaceCredits}>
                            <Coins aria-hidden />
                            <span className="workspace-account-card-copy">查看各空间额度</span>
                            <ChevronRight aria-hidden />
                        </button>
                    ) : null}
                </div>
            ) : null}
            <nav className="workspace-account-card-actions" aria-label={t("shell.account.actions")}>
                <Link to="/settings?section=profile" onClick={onNavigate}>
                    <Settings aria-hidden />
                    {t("shell.account.settings")}
                </Link>
                {referralAvailable ? (
                    <Link to="/referral" onClick={onNavigate}>
                        <Gift aria-hidden />
                        {t("shell.account.referral")}
                    </Link>
                ) : null}
                {user.role === "admin" ? (
                    <Link to="/admin" onClick={onNavigate}>
                        <ShieldCheck aria-hidden />
                        {t("shell.account.adminConsole")}
                    </Link>
                ) : null}
                <ShadcnButton variant="ghost" size="sm" className="w-full justify-start text-red-400 hover:bg-red-500/10 hover:text-red-300" loading={loggingOut} onClick={() => void handleLogout()}>
                    {!loggingOut ? <LogOut className="size-4" aria-hidden /> : null}
                    {t("shell.account.logout")}
                </ShadcnButton>
            </nav>
        </section>
    );
}
