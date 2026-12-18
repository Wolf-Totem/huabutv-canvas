import { Suspense, useEffect, useState, type ComponentProps } from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useLocation, useNavigate } from "react-router";

import type { WorkspaceWalletModal } from "@/components/layout/workspace-wallet-modal";
import type { LegacyAntdScope } from "@/components/layout/legacy-antd-scope";

import { useMembershipBoundary } from "@/components/payment/membership";
import { paymentOptionsFromProviders } from "@/lib/payment-options";
import { preloadableLazy } from "@/lib/preloadable-lazy";
import { extractRedeemCode } from "@/lib/redeem-code";
import { openWorkspaceWallet, WORKSPACE_WALLET_OPEN_EVENT, type WorkspaceWalletOpenDetail } from "@/lib/workspace-wallet";
import { getPaymentSettings, listPaymentProviders, listTopupProducts } from "@/services/api/payments";
import { useUserStore } from "@/stores/use-user-store";

export const walletTopupConfigQueryKey = ["wallet-topup-config"] as const;

export async function fetchWalletTopupConfig() {
    const [productResult, providerResult, settingsResult] = await Promise.all([listTopupProducts(), listPaymentProviders(), getPaymentSettings()]);
    const enabledProducts = productResult.products.filter((item) => item.enabled);
    const usableProviders = providerResult.providers.filter((item) => item.enabled && item.pluginEnabled && item.configured);
    const options = paymentOptionsFromProviders(usableProviders);
    return {
        products: enabledProducts,
        paymentOptions: options,
        usdCnyRate: settingsResult.settings.usdCnyRate || "",
    };
}

const LazyWorkspaceWalletModal = preloadableLazy<ComponentProps<typeof WorkspaceWalletModal>>(() => import("@/components/layout/workspace-wallet-modal").then((module) => ({ default: module.WorkspaceWalletModal })));
const LazyLegacyAntdScope = preloadableLazy<ComponentProps<typeof LegacyAntdScope>>(() => import("@/components/layout/legacy-antd-scope"));

/** 登录后空闲或鼠标悬停「充值/兑换」按钮时预热套餐与弹窗资源，点击打开钱包实现 0ms 秒开。 */
export function prefetchWalletTopupConfig(queryClient: QueryClient, preloadBundle = false) {
    if (useUserStore.getState().features.onlinePaymentEnabled) {
        void queryClient.prefetchQuery({
            queryKey: walletTopupConfigQueryKey,
            queryFn: fetchWalletTopupConfig,
            staleTime: 60_000,
        });
    }
    if (preloadBundle) {
        void LazyWorkspaceWalletModal.preload();
        void LazyLegacyAntdScope.preload();
    }
}

export function WorkspaceWalletHost() {
    useMembershipBoundary();
    const queryClient = useQueryClient();
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
    const onlinePaymentEnabled = useUserStore((state) => state.features.onlinePaymentEnabled);
    const redeemShopEnabled = useUserStore((state) => state.features.redeemShopEnabled);
    const loggedIn = useUserStore((state) => Boolean(state.user));
    const userId = useUserStore((state) => state.user?.id);
    const { pathname, search } = useLocation();
    const navigate = useNavigate();
    const [open, setOpen] = useState(false);
    const [everOpened, setEverOpened] = useState(false);
    const [openDetail, setOpenDetail] = useState<WorkspaceWalletOpenDetail>({});

    useEffect(() => {
        if (!loggedIn || !userId) return;
        const timer = window.setTimeout(() => {
            prefetchWalletTopupConfig(queryClient, !onlinePaymentEnabled || redeemShopEnabled);
        }, 1200);
        return () => window.clearTimeout(timer);
    }, [loggedIn, userId, onlinePaymentEnabled, redeemShopEnabled, queryClient]);

    // 积分关闭时仍要能打开钱包兑换存储容量/会员卡或购买存储空间。
    const applyOpen = (detail: WorkspaceWalletOpenDetail = {}) => {
        setEverOpened(true);
        setOpenDetail(detail);
        setOpen(true);
    };

    useEffect(() => {
        const handleOpen = (raw: Event) => {
            applyOpen((raw as CustomEvent<WorkspaceWalletOpenDetail>).detail || {});
        };
        window.addEventListener(WORKSPACE_WALLET_OPEN_EVENT, handleOpen);
        return () => window.removeEventListener(WORKSPACE_WALLET_OPEN_EVENT, handleOpen);
    }, []);

    // 支持外链回跳 ?redeem=32位码 自动弹窗并尝试自动兑换。
    useEffect(() => {
        if (!loggedIn || !search) return;
        const params = new URLSearchParams(search);
        const redeemParam = params.get("redeem");
        if (!redeemParam) return;
        const extracted = extractRedeemCode(redeemParam);
        if (!extracted) return;
        params.delete("redeem");
        const nextSearch = params.toString();
        navigate(`${pathname}${nextSearch ? `?${nextSearch}` : ""}`, { replace: true });
        openWorkspaceWallet({ tab: "redeem", redeemCode: extracted });
    }, [loggedIn, navigate, pathname, search]);

    useEffect(() => {
        if (pathname !== "/wallet") return;
        const params = new URLSearchParams(search);
        const redeemParam = params.get("redeem");
        openWorkspaceWallet({
            paymentOrderId: params.get("paymentOrder") || undefined,
            paymentInvalid: params.get("payment") === "invalid",
            redeemCode: redeemParam ? extractRedeemCode(redeemParam) || undefined : undefined,
        });
        navigate("/", { replace: true });
    }, [navigate, pathname, search]);

    if (!loggedIn || (!open && !everOpened)) return null;
    return (
        <Suspense fallback={null}>
            <LazyLegacyAntdScope workspace>
                <LazyWorkspaceWalletModal
                    open={open}
                    creditsEnabled={creditsEnabled}
                    onlinePaymentEnabled={onlinePaymentEnabled}
                    redeemShopEnabled={redeemShopEnabled}
                    initialTab={openDetail.tab}
                    initialCategory={openDetail.category}
                    initialRedeemCode={openDetail.redeemCode}
                    pendingPaymentOrderId={openDetail.paymentOrderId}
                    paymentInvalid={openDetail.paymentInvalid}
                    onClose={() => {
                        setOpen(false);
                        setOpenDetail({});
                    }}
                />
            </LazyLegacyAntdScope>
        </Suspense>
    );
}
