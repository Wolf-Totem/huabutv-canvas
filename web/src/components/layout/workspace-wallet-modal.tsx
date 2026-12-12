import { useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { App, Button, Input, Skeleton } from "antd";
import { ChevronLeft, ChevronRight, CircleAlert, Coins, CreditCard, HardDrive, History, RefreshCw, TicketCheck, WalletCards } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router";
import { useTranslation } from "react-i18next";

import { UserAvatar } from "@/components/layout/user-avatar";
import { WalletTopupPanel, type TopupCategory } from "@/components/layout/workspace-wallet-topup";
import { WalletHistoryRow } from "@/components/layout/workspace-wallet-history-row";
import { usePaymentOrderFlow } from "@/components/payment/use-payment-order-flow";
import { membershipQueryKey, refreshMembershipAccess, useMembershipBoundary } from "@/components/payment/membership";
import { getMembership } from "@/services/api/membership";
import { PaymentOrdersPanel, paymentOrdersQueryKey } from "@/components/payment/payment-orders-panel";
import { AppModal } from "@/components/ui/product/app-modal";
import { formatCredits } from "@/constant/credits";
import { useAccountFileStorageUsage } from "@/hooks/use-account-file-storage-usage";
import { accountFileStorageUsageQueryKey, accountStorageMeter } from "@/lib/account-storage-usage";
import { estimatePaymentCharge, paymentOptionsFromProviders, type PaymentOption } from "@/lib/payment-options";
import { getPaymentSettings, listPaymentProviders, listTopupProducts, type PaymentOrder, type TopupProduct, type TopupProductKind } from "@/services/api/payments";
import { listMyStorageGrants } from "@/services/api/storage-grants";
import { getWallet, redeemCredits, type WalletHistoryType, type WalletSummary } from "@/services/api/wallet";
import { openWorkspaceWallet, WORKSPACE_WALLET_OPEN_EVENT, type WorkspaceWalletOpenDetail } from "@/lib/workspace-wallet";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";

type WalletModalTab = "topup" | "redeem" | "income" | "history" | "orders";

const storageGrantsQueryKey = ["account-storage-grants"] as const;
const walletTopupConfigQueryKey = ["wallet-topup-config"] as const;

async function fetchWalletTopupConfig() {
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

/** 登录后空闲或鼠标悬停「充值」按钮时预热套餐与支付渠道，点击打开钱包实现 0ms 秒开。 */
export function prefetchWalletTopupConfig(queryClient: QueryClient) {
    void queryClient.prefetchQuery({
        queryKey: walletTopupConfigQueryKey,
        queryFn: fetchWalletTopupConfig,
        staleTime: 60_000,
    });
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

    if (!loggedIn) return null;
    return (
        <WorkspaceWalletModal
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
    );
}

export function WorkspaceWalletModal({
    open,
    onClose,
    creditsEnabled = true,
    initialTab,
    initialCategory,
    pendingPaymentOrderId,
    paymentInvalid,
}: {
    open: boolean;
    onClose: () => void;
    creditsEnabled?: boolean;
    initialTab?: WalletModalTab;
    initialCategory?: TopupCategory;
    pendingPaymentOrderId?: string;
    paymentInvalid?: boolean;
}) {
    const { t } = useTranslation();
    const { message } = App.useApp();
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const redeemPurchaseUrl = useAppearanceStore((state) => state.appearance.redeemPurchaseUrl);
    const [tab, setTab] = useState<WalletModalTab>("topup");
    const [focusKind, setFocusKind] = useState<TopupProductKind | undefined>();
    const [focusToken, setFocusToken] = useState(0);
    const [walletResult, setWalletResult] = useState<{ type: WalletHistoryType; data: WalletSummary } | null>(null);
    const [walletLoading, setWalletLoading] = useState(false);
    const [walletError, setWalletError] = useState("");
    const [page, setPage] = useState(1);
    const [selectedProductId, setSelectedProductId] = useState("");
    const [selectedOptionKey, setSelectedOptionKey] = useState("");
    const [code, setCode] = useState("");
    const [redeeming, setRedeeming] = useState(false);
    const requestSequence = useRef(0);
    const storageQuery = useAccountFileStorageUsage(open);
    const topupConfigQuery = useQuery({
        queryKey: walletTopupConfigQueryKey,
        queryFn: fetchWalletTopupConfig,
        enabled: open,
        staleTime: 60_000,
        gcTime: 10 * 60_000,
    });
    const products = topupConfigQuery.data?.products || [];
    const paymentOptions = topupConfigQuery.data?.paymentOptions || [];
    const usdCnyRate = topupConfigQuery.data?.usdCnyRate || "";
    const paymentsLoading = topupConfigQuery.isLoading && !topupConfigQuery.data;
    const membershipEnd = useUserStore((state) => state.userGroup?.membershipEndsAt);
    const currentUser = useUserStore((state) => state.user);
    const userId = currentUser?.id;
    const membership = useQuery({ queryKey: [...membershipQueryKey, userId], queryFn: getMembership, enabled: open && (Boolean(membershipEnd) || products.some((p) => p.kind === "membership")) });
    const grantsQuery = useQuery({ queryKey: storageGrantsQueryKey, queryFn: listMyStorageGrants, enabled: open, staleTime: 60_000 });
    const storageMeter = accountStorageMeter(storageQuery.data);

    const selectedProduct = useMemo(() => products.find((item) => item.id === selectedProductId), [products, selectedProductId]);
    const selectedOption = useMemo(() => paymentOptions.find((item) => item.key === selectedOptionKey), [paymentOptions, selectedOptionKey]);
    const activeTab: WalletModalTab = creditsEnabled || tab === "orders" ? tab : "topup";
    const historyType = activeTab === "income" ? "income" : "expenses";
    const wallet = walletResult?.data;
    const historyWallet = walletResult?.type === historyType ? wallet : undefined;

    const reloadWallet = async (targetPage = page, targetType: WalletHistoryType = historyType) => {
        if (!creditsEnabled) return;
        const sequence = ++requestSequence.current;
        setWalletLoading(true);
        setWalletError("");
        try {
            const result = await getWallet(targetPage, 20, targetType);
            if (sequence === requestSequence.current) setWalletResult({ type: targetType, data: result });
        } catch (error) {
            if (sequence === requestSequence.current) setWalletError(error instanceof Error ? error.message : t("account.wallet.loadFailed"));
        } finally {
            if (sequence === requestSequence.current) setWalletLoading(false);
        }
    };

    const openHistory = (nextTab: "income" | "history") => {
        setTab(nextTab);
        setPage(1);
        void reloadWallet(1, nextTab === "income" ? "income" : "expenses");
    };

    useEffect(() => {
        if (!open) return;
        setTab(initialTab || "topup");
        setFocusKind(initialCategory && initialCategory !== "all" ? initialCategory : undefined);
        setPage(1);
        void reloadWallet(1, initialTab === "income" ? "income" : "expenses");
    }, [open]);

    useEffect(() => {
        if (!open || !topupConfigQuery.data) return;
        const { products: enabledProducts, paymentOptions: options } = topupConfigQuery.data;
        const preferred = enabledProducts.filter((item) => !initialCategory || initialCategory === "all" || item.kind === initialCategory);
        setSelectedProductId((current) => (current && enabledProducts.some((item) => item.id === current) && !initialCategory ? current : preferred.find((item) => item.canPurchase)?.id || enabledProducts.find((item) => item.canPurchase)?.id || ""));
        setSelectedOptionKey((current) => (current && options.some((item) => item.key === current) ? current : options[0]?.key || ""));
    }, [open, topupConfigQuery.data, initialCategory]);

    useEffect(() => {
        if (!open || !topupConfigQuery.isError) return;
        const error = topupConfigQuery.error;
        message.error(error instanceof Error ? error.message : t("account.wallet.configLoadFailed"));
    }, [open, topupConfigQuery.isError, topupConfigQuery.error]);

    useEffect(() => {
        if (!open || !paymentInvalid) return;
        message.error(t("account.wallet.paymentInvalid"));
    }, [open, paymentInvalid]);

    const announceWalletUpdated = async () => {
        setPage(1);
        await reloadWallet(1);
        window.dispatchEvent(new CustomEvent("wallet:updated"));
    };

    const announceGranted = async (order: PaymentOrder) => {
        if (order.productKind === "membership") {
            await Promise.all([announceWalletUpdated(), membership.refetch({ throwOnError: true }), refreshMembershipAccess(), queryClient.invalidateQueries({ queryKey: ["drama-models"] })]);
            return;
        }
        if (order.productKind === "storage") {
            await Promise.all([queryClient.invalidateQueries({ queryKey: accountFileStorageUsageQueryKey }), queryClient.invalidateQueries({ queryKey: storageGrantsQueryKey })]);
            return;
        }
        await announceWalletUpdated();
    };

    const payment = usePaymentOrderFlow({ onGranted: announceGranted });

    useEffect(() => {
        if (payment.order) void queryClient.invalidateQueries({ queryKey: paymentOrdersQueryKey });
    }, [payment.order, queryClient]);

    useEffect(() => {
        payment.resetIdempotency();
    }, [selectedProductId, selectedOptionKey]);

    // 换了套餐后，当前支付入口可能因币种无法换算而不可用，改选第一个可用入口。
    useEffect(() => {
        if (!selectedProduct || !paymentOptions.length) return;
        const payable = (option: PaymentOption) => Boolean(estimatePaymentCharge(selectedProduct.amountFen, selectedProduct.currency, option.settlementCurrency, usdCnyRate));
        if (selectedOption && payable(selectedOption)) return;
        const next = paymentOptions.find(payable);
        if (next) setSelectedOptionKey(next.key);
    }, [selectedProduct, paymentOptions, selectedOption, usdCnyRate]);

    useEffect(() => {
        if (!open || !pendingPaymentOrderId) return;
        void payment.showOrder(pendingPaymentOrderId);
    }, [open, pendingPaymentOrderId]);

    const redeem = async () => {
        const normalized = code.trim().toLowerCase();
        if (normalized.length !== 32) {
            message.error(t("account.wallet.redeemCodeInvalid"));
            return;
        }
        setRedeeming(true);
        try {
            await redeemCredits(normalized);
            setCode("");
            await announceWalletUpdated();
            message.success(t("account.wallet.redeemSuccess"));
        } catch (error) {
            message.error(error instanceof Error ? error.message : t("account.wallet.redeemFailed"));
        } finally {
            setRedeeming(false);
        }
    };

    const startPayment = async (overrideProduct?: TopupProduct) => {
        const targetProduct = overrideProduct || selectedProduct;
        if (!targetProduct) {
            message.error(t("account.wallet.selectRequired"));
            return;
        }
        if (!targetProduct.canPurchase) {
            message.error(t("account.wallet.productUnavailable"));
            return;
        }
        const resolvedOption =
            (selectedOption && estimatePaymentCharge(targetProduct.amountFen, targetProduct.currency, selectedOption.settlementCurrency, usdCnyRate) ? selectedOption : undefined) ||
            paymentOptions.find((option) => Boolean(estimatePaymentCharge(targetProduct.amountFen, targetProduct.currency, option.settlementCurrency, usdCnyRate)));
        if (!resolvedOption) {
            message.error(t("account.wallet.selectRequired"));
            return;
        }
        if (overrideProduct && overrideProduct.id !== selectedProductId) {
            setSelectedProductId(overrideProduct.id);
        }
        if (resolvedOption.key !== selectedOptionKey) {
            setSelectedOptionKey(resolvedOption.key);
        }
        await payment.start(targetProduct.id, resolvedOption.providerId, resolvedOption.method, targetProduct.kind === "membership" ? targetProduct.updatedAt : undefined);
    };

    // 定位到某类套餐：滚动到分组，并在当前选中项不属于该类时改选该类第一个可买套餐。
    const focusProducts = (kind: TopupProductKind) => {
        setTab("topup");
        setFocusKind(kind);
        setFocusToken((value) => value + 1);
        if (selectedProduct?.kind === kind) return;
        const next = products.find((item) => item.kind === kind && item.canPurchase);
        if (next) setSelectedProductId(next.id);
    };

    const account = wallet?.account;
    const available = account ? account.availableMicrocredits + (account.imageAvailableMicrocredits || 0) + (account.videoAvailableMicrocredits || 0) : 0;
    const reserved = account ? account.reservedMicrocredits + (account.imageReservedMicrocredits || 0) + (account.videoReservedMicrocredits || 0) : 0;
    const hasRestrictedCredits = Boolean(account && ((account.imageAvailableMicrocredits || 0) > 0 || (account.videoAvailableMicrocredits || 0) > 0));
    const totalPages = Math.max(1, Math.ceil((historyWallet?.total || 0) / 20));

    return (
        <>
            <AppModal
                flush
                open={open}
                title={null}
                footer={null}
                centered={false}
                width="100vw"
                style={{ top: 0, maxWidth: "100vw", padding: 0, margin: 0 }}
                onCancel={onClose}
                rootClassName="workspace-wallet-modal workspace-wallet-theater workspace-wallet-fullscreen"
            >
                <div className="workspace-wallet-shell is-theater">
                    <header className="wallet-theater-topbar">
                        <div className="wallet-theater-user">
                            {currentUser ? <UserAvatar user={currentUser} className="wallet-theater-avatar" /> : null}
                            <strong className="wallet-theater-username">{currentUser?.displayName || currentUser?.username || t("nav.tools.wallet")}</strong>
                            {creditsEnabled ? (
                                <span
                                    className="wallet-theater-stat-pill is-credits"
                                    title={hasRestrictedCredits && account ? `通用 ${formatCredits(account.availableMicrocredits, 6)}` : t("account.wallet.reserved", { amount: wallet ? formatCredits(reserved, 6) : "--" })}
                                >
                                    <Coins className="size-3.5" aria-hidden="true" />
                                    <span>{t("shell.credits")}</span>
                                    <b>{wallet ? formatCredits(available, 6) : "--"}</b>
                                </span>
                            ) : null}
                            <button type="button" className="wallet-theater-stat-pill is-storage" aria-label={t("account.wallet.viewStorage")} onClick={() => focusProducts("storage")}>
                                <HardDrive className="size-3.5" aria-hidden="true" />
                                <span>{storageQuery.data ? `${storageMeter.usedLabel} / ${storageMeter.totalLabel}` : "--"}</span>
                            </button>
                        </div>

                        <div className="workspace-wallet-tabs wallet-theater-tabs" role="tablist" aria-label={t("nav.tools.wallet")}>
                            <button type="button" role="tab" aria-selected={activeTab === "topup"} onClick={() => setTab("topup")}>
                                <WalletCards />
                                {t("account.wallet.tabTopup")}
                            </button>
                            <button type="button" role="tab" aria-selected={activeTab === "orders"} onClick={() => setTab("orders")}>
                                <CreditCard />
                                {t("account.payment.ordersTitle")}
                            </button>
                            {creditsEnabled ? (
                                <>
                                    <button type="button" role="tab" aria-selected={activeTab === "redeem"} onClick={() => setTab("redeem")}>
                                        <TicketCheck />
                                        {t("account.wallet.tabRedeem")}
                                    </button>
                                    <button type="button" role="tab" aria-selected={activeTab === "income"} onClick={() => openHistory("income")}>
                                        <Coins />
                                        {t("account.wallet.tabIncome")}
                                    </button>
                                    <button type="button" role="tab" aria-selected={activeTab === "history"} onClick={() => openHistory("history")}>
                                        <History />
                                        {t("account.wallet.tabHistory")}
                                    </button>
                                </>
                            ) : null}
                        </div>
                    </header>

                    {activeTab === "orders" ? (
                        <PaymentOrdersPanel onOpen={(id) => void payment.showOrder(id)} />
                    ) : activeTab === "topup" ? (
                        <WalletTopupPanel
                            loading={paymentsLoading}
                            products={products}
                            membership={membership.data}
                            membershipError={membership.error?.message}
                            paymentOptions={paymentOptions}
                            usdCnyRate={usdCnyRate}
                            focusKind={focusKind}
                            focusToken={focusToken}
                            selectedProduct={selectedProduct}
                            onSelectProduct={setSelectedProductId}
                            selectedOptionKey={selectedOptionKey}
                            onSelectOption={setSelectedOptionKey}
                            creating={payment.creating}
                            onPay={(product) => void startPayment(product)}
                            storageUsage={storageQuery.data}
                            storageGrants={grantsQuery.data?.grants || []}
                            onCleanAssets={() => {
                                onClose();
                                navigate("/assets");
                            }}
                        />
                    ) : activeTab === "redeem" ? (
                        <div className="workspace-wallet-content is-redeem">
                            <section className="workspace-wallet-section is-redeem">
                                <div className="workspace-wallet-section-heading">
                                    <div>
                                        <h3>{t("account.wallet.redeemTitle")}</h3>
                                        <p>
                                            {t("account.wallet.redeemDescription")}
                                            {redeemPurchaseUrl ? (
                                                <a className="workspace-wallet-redeem-link" href={redeemPurchaseUrl} target="_blank" rel="noopener noreferrer">
                                                    {t("account.wallet.redeemGet")}
                                                </a>
                                            ) : null}
                                        </p>
                                    </div>
                                    <TicketCheck />
                                </div>
                                <div className="workspace-wallet-redeem-row">
                                    <Input size="large" value={code} maxLength={32} placeholder={t("account.wallet.redeemPlaceholder")} onChange={(event) => setCode(event.target.value.replace(/\s/g, ""))} onPressEnter={() => void redeem()} />
                                    <Button size="large" loading={redeeming} disabled={code.trim().length !== 32} onClick={() => void redeem()}>
                                        {t("account.wallet.redeemSubmit")}
                                    </Button>
                                </div>
                            </section>
                        </div>
                    ) : (
                        <div className="workspace-wallet-content is-history">
                            <div className="workspace-wallet-history-toolbar">
                                <div>
                                    <h3>{t(activeTab === "income" ? "account.wallet.tabIncome" : "account.wallet.tabHistory")}</h3>
                                    <p>{t(activeTab === "income" ? "account.wallet.incomeDescription" : "account.wallet.historyDescription")}</p>
                                </div>
                                <Button type="text" icon={<RefreshCw />} loading={walletLoading} onClick={() => void reloadWallet(page)}>
                                    {t("common.refresh")}
                                </Button>
                            </div>
                            <div className="workspace-wallet-history-scroll">
                                {walletError ? (
                                    <div className="workspace-wallet-inline-state is-error">
                                        <CircleAlert />
                                        <div>
                                            <strong>{t("account.wallet.historyLoadFailed")}</strong>
                                            <span>{walletError}</span>
                                        </div>
                                        <Button onClick={() => void reloadWallet(page)}>{t("common.retry")}</Button>
                                    </div>
                                ) : walletLoading && !historyWallet ? (
                                    <Skeleton active paragraph={{ rows: 6 }} />
                                ) : historyWallet?.entries.length ? (
                                    <div className="workspace-wallet-ledger">
                                        {historyWallet.entries.map((entry) => (
                                            <WalletHistoryRow key={`${entry.type}:${entry.id}`} entry={entry} />
                                        ))}
                                    </div>
                                ) : (
                                    <div className="workspace-wallet-empty">
                                        <History />
                                        <strong>{t(activeTab === "income" ? "account.wallet.incomeEmpty" : "account.wallet.historyEmpty")}</strong>
                                        <span>{t(activeTab === "income" ? "account.wallet.incomeEmptyHint" : "account.wallet.historyEmptyHint")}</span>
                                    </div>
                                )}
                            </div>
                            <div className="workspace-wallet-pagination">
                                <span>{t("account.wallet.pageOf", { page, total: totalPages })}</span>
                                <button
                                    type="button"
                                    disabled={page <= 1 || walletLoading}
                                    aria-label={t("account.layout.pagination.prev")}
                                    onClick={() => {
                                        const next = page - 1;
                                        setPage(next);
                                        void reloadWallet(next);
                                    }}
                                >
                                    <ChevronLeft />
                                </button>
                                <button
                                    type="button"
                                    disabled={page >= totalPages || walletLoading}
                                    aria-label={t("account.layout.pagination.next")}
                                    onClick={() => {
                                        const next = page + 1;
                                        setPage(next);
                                        void reloadWallet(next);
                                    }}
                                >
                                    <ChevronRight />
                                </button>
                            </div>
                        </div>
                    )}
                </div>
            </AppModal>

            {payment.dialog}
        </>
    );
}
