import { Suspense, useEffect, useState, type ComponentProps } from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useLocation, useNavigate } from "react-router";

import type { WorkspaceWalletModal } from "@/components/layout/workspace-wallet-modal";
import type { LegacyAntdScope } from "@/components/layout/legacy-antd-scope";

import { useMembershipBoundary } from "@/components/payment/membership";
import { paymentOptionsFromProviders } from "@/lib/payment-options";
import { preloadableLazy } from "@/lib/preloadable-lazy";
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

/** 登录后空闲或鼠标悬停「充值」按钮时预热套餐与支付渠道，点击打开钱包实现 0ms 秒开。 */
export function prefetchWalletTopupConfig(queryClient: QueryClient, preloadBundle = false) {
    void queryClient.prefetchQuery({
        queryKey: walletTopupConfigQueryKey,
        queryFn: fetchWalletTopupConfig,
        staleTime: 60_000,
    });
    if (preloadBundle) {
        void LazyWorkspaceWalletModal.preload();
        void LazyLegacyAntdScope.preload();
    }
}

export function WorkspaceWalletHost() {
    useMembershipBoundary();
    const queryClient = useQueryClient();
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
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
            prefetchWalletTopupConfig(queryClient);
        }, 1200);
        return () => window.clearTimeout(timer);
    }, [loggedIn, userId, queryClient]);

    // 积分关闭时仍要能打开充值页购买存储空间，只是隐藏积分余额、兑换和积分记录。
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

    useEffect(() => {
        if (pathname !== "/wallet") return;
        const params = new URLSearchParams(search);
        openWorkspaceWallet({
            paymentOrderId: params.get("paymentOrder") || undefined,
            paymentInvalid: params.get("payment") === "invalid",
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
                    initialTab={openDetail.tab}
                    initialCategory={openDetail.category}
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
