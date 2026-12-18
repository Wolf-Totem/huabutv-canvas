import { useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Input, Skeleton, type InputRef } from "antd";
import { ArrowUpRight, Check, CheckCircle2, ChevronLeft, ChevronRight, CircleAlert, ClipboardPaste, Coins, CreditCard, Crown, ExternalLink, HardDrive, History, RefreshCw, Search, ShoppingBag, TicketCheck, WalletCards, Zap } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ClipboardEvent } from "react";
import { useNavigate } from "react-router";
import { useTranslation } from "react-i18next";

import { UserAvatar } from "@/components/layout/user-avatar";
import { WalletTopupPanel, type TopupCategory } from "@/components/layout/workspace-wallet-topup";
import { WalletHistoryRow } from "@/components/layout/workspace-wallet-history-row";
import { fetchWalletTopupConfig, walletTopupConfigQueryKey } from "@/components/layout/workspace-wallet-host";
import { usePaymentOrderFlow } from "@/components/payment/use-payment-order-flow";
import { membershipQueryKey, refreshMembershipAccess } from "@/components/payment/membership";
import { getMembership } from "@/services/api/membership";
import { PaymentOrdersPanel, paymentOrdersQueryKey } from "@/components/payment/payment-orders-panel";
import { AppModal } from "@/components/ui/product/app-modal";
import { formatCredits } from "@/constant/credits";
import { useAccountFileStorageUsage } from "@/hooks/use-account-file-storage-usage";
import { accountFileStorageUsageQueryKey, accountStorageMeter } from "@/lib/account-storage-usage";
import { estimatePaymentCharge, type PaymentOption } from "@/lib/payment-options";
import { extractRedeemCode, formatRedeemSuccessMessage } from "@/lib/redeem-code";
import { type PaymentOrder, type TopupProduct, type TopupProductKind } from "@/services/api/payments";
import { listMyStorageGrants } from "@/services/api/storage-grants";
import { getRedeemShopCatalog, getWallet, redeemCredits, type RedeemShopGood, type WalletHistoryType, type WalletSummary } from "@/services/api/wallet";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";

type WalletModalTab = "topup" | "redeem" | "income" | "history" | "orders";

const storageGrantsQueryKey = ["account-storage-grants"] as const;

export function WorkspaceWalletModal({
    open,
    onClose,
    creditsEnabled = true,
    onlinePaymentEnabled = true,
    initialTab,
    initialCategory,
    initialRedeemCode,
    pendingPaymentOrderId,
    paymentInvalid,
}: {
    open: boolean;
    onClose: () => void;
    creditsEnabled?: boolean;
    onlinePaymentEnabled?: boolean;
    initialTab?: WalletModalTab;
    initialCategory?: TopupCategory;
    initialRedeemCode?: string;
    pendingPaymentOrderId?: string;
    paymentInvalid?: boolean;
}) {
    const { t } = useTranslation();
    const { message } = App.useApp();
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const redeemPurchaseUrl = useAppearanceStore((state) => state.appearance.redeemPurchaseUrl);
    const defaultTab: WalletModalTab = onlinePaymentEnabled ? "topup" : "redeem";
    const [tab, setTab] = useState<WalletModalTab>(defaultTab);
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
    const [lastRedeemNotice, setLastRedeemNotice] = useState("");
    const [shopCategoryId, setShopCategoryId] = useState<number>(0);
    const [shopKeyword, setShopKeyword] = useState("");
    const [shopRefreshing, setShopRefreshing] = useState(false);
    const [pasteAttention, setPasteAttention] = useState(false);
    const awaitingShopReturnRef = useRef(false);
    const redeemInputRef = useRef<InputRef>(null);
    const redeemingRef = useRef(false);
    const requestSequence = useRef(0);
    const storageQuery = useAccountFileStorageUsage(open);
    const topupConfigQuery = useQuery({
        queryKey: walletTopupConfigQueryKey,
        queryFn: fetchWalletTopupConfig,
        enabled: open && onlinePaymentEnabled,
        staleTime: 60_000,
        gcTime: 10 * 60_000,
    });
    const products = topupConfigQuery.data?.products || [];
    const paymentOptions = topupConfigQuery.data?.paymentOptions || [];
    const usdCnyRate = topupConfigQuery.data?.usdCnyRate || "";
    const paymentsLoading = topupConfigQuery.isLoading && !topupConfigQuery.data;
    const userGroup = useUserStore((state) => state.userGroup);
    const membershipEnd = userGroup?.membershipEndsAt;
    const currentUser = useUserStore((state) => state.user);
    const userId = currentUser?.id;
    const membership = useQuery({
        queryKey: [...membershipQueryKey, userId],
        queryFn: getMembership,
        enabled: open && (Boolean(membershipEnd) || !onlinePaymentEnabled || products.some((p) => p.kind === "membership")),
    });
    const grantsQuery = useQuery({ queryKey: storageGrantsQueryKey, queryFn: listMyStorageGrants, enabled: open, staleTime: 60_000 });
    const storageMeter = accountStorageMeter(storageQuery.data);
    const activeTab: WalletModalTab = useMemo(() => {
        if (!onlinePaymentEnabled) {
            if (tab === "income" || tab === "history") return creditsEnabled ? tab : "redeem";
            return "redeem";
        }
        if (creditsEnabled || tab === "orders" || tab === "redeem") return tab;
        return "topup";
    }, [onlinePaymentEnabled, creditsEnabled, tab]);
    const redeemShopQuery = useQuery({
        queryKey: ["wallet-redeem-shop", redeemPurchaseUrl],
        queryFn: async () => (await getRedeemShopCatalog(false)).catalog,
        enabled: open && activeTab === "redeem" && Boolean(redeemPurchaseUrl),
        staleTime: 45_000,
        retry: 1,
    });
    const shopCatalog = redeemShopQuery.data;

    const selectedProduct = useMemo(() => products.find((item) => item.id === selectedProductId), [products, selectedProductId]);
    const selectedOption = useMemo(() => paymentOptions.find((item) => item.key === selectedOptionKey), [paymentOptions, selectedOptionKey]);

    const filteredShopGoods = useMemo(() => {
        const list = shopCatalog?.goods || [];
        const needle = shopKeyword.trim().toLowerCase();
        return list.filter((item) => {
            if (shopCategoryId !== 0 && item.categoryId !== shopCategoryId) return false;
            if (!needle) return true;
            return item.name.toLowerCase().includes(needle) || (item.categoryName || "").toLowerCase().includes(needle) || (item.description || "").toLowerCase().includes(needle);
        });
    }, [shopCatalog?.goods, shopCategoryId, shopKeyword]);

    useEffect(() => {
        if (!open || activeTab !== "redeem") return;
        const onWindowFocus = () => {
            if (!awaitingShopReturnRef.current) return;
            awaitingShopReturnRef.current = false;
            setPasteAttention(true);
            redeemInputRef.current?.focus();
            window.setTimeout(() => setPasteAttention(false), 6000);
        };
        window.addEventListener("focus", onWindowFocus);
        return () => window.removeEventListener("focus", onWindowFocus);
    }, [open, activeTab]);

    const handleRefreshShop = async () => {
        if (shopRefreshing) return;
        setShopRefreshing(true);
        try {
            const res = await getRedeemShopCatalog(true);
            queryClient.setQueryData(["wallet-redeem-shop", redeemPurchaseUrl], res.catalog);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "刷新发卡商品失败，请稍后重试");
        } finally {
            setShopRefreshing(false);
        }
    };

    const handleOpenGood = (good: RedeemShopGood) => {
        awaitingShopReturnRef.current = true;
        message.info(`已在新窗口打开「${good.name}」购买页，付款后复制 32 位卡密回到本页粘贴即可自动到账`);
    };

    const formatShopPrice = (price: number) => {
        if (!Number.isFinite(price)) return "0";
        return Number.isInteger(price) ? String(price) : price.toFixed(2).replace(/\.?0+$/, "");
    };

    const historyType = activeTab === "income" ? "income" : "expenses";
    const wallet = walletResult?.data;
    const historyWallet = walletResult?.type === historyType ? wallet : undefined;

    const reloadWallet = useCallback(
        async (targetPage = page, targetType: WalletHistoryType = historyType) => {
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
        },
        [creditsEnabled, historyType, page, t],
    );

    const openHistory = (nextTab: "income" | "history") => {
        setTab(nextTab);
        setPage(1);
        void reloadWallet(1, nextTab === "income" ? "income" : "expenses");
    };

    const announceWalletUpdated = useCallback(async () => {
        setPage(1);
        await reloadWallet(1);
        window.dispatchEvent(new CustomEvent("wallet:updated"));
    }, [reloadWallet]);

    const redeemByCode = useCallback(
        async (rawCode?: string) => {
            if (redeemingRef.current) return;
            const candidate = rawCode !== undefined ? rawCode : code;
            const extracted = extractRedeemCode(candidate) || candidate.trim().toLowerCase();
            if (extracted.length !== 32) {
                message.error(t("account.wallet.redeemCodeInvalid"));
                return;
            }
            redeemingRef.current = true;
            setRedeeming(true);
            try {
                const result = await redeemCredits(extracted);
                setCode("");
                const reward = result.reward;
                const successText = formatRedeemSuccessMessage(reward);
                setLastRedeemNotice(successText);
                const refreshes: Promise<unknown>[] = [announceWalletUpdated()];
                if (!reward || reward.kind === "storage") {
                    refreshes.push(queryClient.invalidateQueries({ queryKey: accountFileStorageUsageQueryKey }), queryClient.invalidateQueries({ queryKey: storageGrantsQueryKey }));
                }
                if (!reward || reward.kind === "membership") {
                    refreshes.push(membership.refetch(), refreshMembershipAccess(), queryClient.invalidateQueries({ queryKey: ["drama-models"] }));
                }
                await Promise.allSettled(refreshes);
                message.success(successText);
            } catch (error) {
                message.error(error instanceof Error ? error.message : t("account.wallet.redeemFailed"));
            } finally {
                redeemingRef.current = false;
                setRedeeming(false);
            }
        },
        [announceWalletUpdated, code, membership, message, queryClient, t],
    );

    useEffect(() => {
        if (!open) return;
        const resolvedInitial: WalletModalTab = !onlinePaymentEnabled ? (initialTab === "income" || initialTab === "history" ? initialTab : "redeem") : initialTab || "topup";
        setTab(resolvedInitial);
        setFocusKind(initialCategory && initialCategory !== "all" ? initialCategory : undefined);
        setPage(1);
        setLastRedeemNotice("");
        void reloadWallet(1, resolvedInitial === "income" ? "income" : "expenses");
        if (initialRedeemCode) {
            setCode(initialRedeemCode);
            void redeemByCode(initialRedeemCode);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open, onlinePaymentEnabled, initialRedeemCode]);

    useEffect(() => {
        if (!open || !onlinePaymentEnabled || !topupConfigQuery.data) return;
        const { products: enabledProducts, paymentOptions: options } = topupConfigQuery.data;
        const preferred = enabledProducts.filter((item) => !initialCategory || initialCategory === "all" || item.kind === initialCategory);
        setSelectedProductId((current) => (current && enabledProducts.some((item) => item.id === current) && !initialCategory ? current : preferred.find((item) => item.canPurchase)?.id || enabledProducts.find((item) => item.canPurchase)?.id || ""));
        setSelectedOptionKey((current) => (current && options.some((item) => item.key === current) ? current : options[0]?.key || ""));
    }, [open, onlinePaymentEnabled, topupConfigQuery.data, initialCategory]);

    useEffect(() => {
        if (!open || !onlinePaymentEnabled || !topupConfigQuery.isError) return;
        const error = topupConfigQuery.error;
        message.error(error instanceof Error ? error.message : t("account.wallet.configLoadFailed"));
    }, [open, onlinePaymentEnabled, topupConfigQuery.isError, topupConfigQuery.error, message, t]);

    useEffect(() => {
        if (!open || !paymentInvalid) return;
        message.error(t("account.wallet.paymentInvalid"));
    }, [open, paymentInvalid, message, t]);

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
        // eslint-disable-next-line react-hooks/exhaustive-deps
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
        if (!open || !onlinePaymentEnabled || !pendingPaymentOrderId) return;
        void payment.showOrder(pendingPaymentOrderId);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open, onlinePaymentEnabled, pendingPaymentOrderId]);

    const handleRedeemPaste = (event: ClipboardEvent<HTMLInputElement>) => {
        const pasted = event.clipboardData?.getData("text") || "";
        const extracted = extractRedeemCode(pasted);
        if (!extracted) return;
        event.preventDefault();
        setCode(extracted);
        void redeemByCode(extracted);
    };

    const handleClipboardPasteAndRedeem = async () => {
        if (redeeming) return;
        if (typeof navigator === "undefined" || !navigator.clipboard?.readText) {
            redeemInputRef.current?.focus();
            message.info("浏览器未开放剪贴板读取，请直接在输入框按 Ctrl+V 粘贴兑换码即可自动兑换");
            return;
        }
        try {
            const text = await navigator.clipboard.readText();
            const extracted = extractRedeemCode(text);
            if (!extracted) {
                redeemInputRef.current?.focus();
                message.warning("剪贴板里没识别到 32 位兑换码，请先在下方付款后复制卡密，再点此按钮");
                return;
            }
            setCode(extracted);
            await redeemByCode(extracted);
        } catch {
            redeemInputRef.current?.focus();
            message.info("请允许读取剪贴板，或直接点输入框按 Ctrl+V 粘贴兑换码即可自动兑换");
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

    // 定位到某类套餐：在线支付关闭时直接聚焦兑换输入框。
    const focusProducts = (kind: TopupProductKind) => {
        if (!onlinePaymentEnabled) {
            setTab("redeem");
            window.requestAnimationFrame(() => redeemInputRef.current?.focus());
            return;
        }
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
    const activeMembershipLabel = useMemo(() => {
        const activePeriod = membership.data?.periods?.[0];
        const endsAt = activePeriod?.endsAt || membershipEnd;
        if (!endsAt) return "";
        const date = new Date(endsAt);
        if (Number.isNaN(date.getTime()) || date.getTime() <= Date.now()) return "";
        const groupTitle = userGroup?.name || activePeriod?.productName || "会员";
        return `${groupTitle} · 至 ${date.toLocaleDateString("zh-CN")}`;
    }, [membership.data?.periods, membershipEnd, userGroup?.name]);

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
                            {activeMembershipLabel ? (
                                <span className="wallet-theater-stat-pill is-membership" title={activeMembershipLabel}>
                                    <Crown className="size-3.5" aria-hidden="true" />
                                    <span>{activeMembershipLabel}</span>
                                </span>
                            ) : null}
                        </div>

                        <div className="workspace-wallet-tabs wallet-theater-tabs" role="tablist" aria-label={t("nav.tools.wallet")}>
                            {onlinePaymentEnabled ? (
                                <>
                                    <button type="button" role="tab" aria-selected={activeTab === "topup"} onClick={() => setTab("topup")}>
                                        <WalletCards />
                                        {t("account.wallet.tabTopup")}
                                    </button>
                                    <button type="button" role="tab" aria-selected={activeTab === "orders"} onClick={() => setTab("orders")}>
                                        <CreditCard />
                                        {t("account.payment.ordersTitle")}
                                    </button>
                                </>
                            ) : null}
                            <button type="button" role="tab" aria-selected={activeTab === "redeem"} onClick={() => setTab("redeem")}>
                                <TicketCheck />
                                {t("account.wallet.tabRedeem")}
                            </button>
                            {creditsEnabled ? (
                                <>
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

                    {onlinePaymentEnabled && activeTab === "orders" ? (
                        <PaymentOrdersPanel onOpen={(id) => void payment.showOrder(id)} />
                    ) : onlinePaymentEnabled && activeTab === "topup" ? (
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
                        <div className="workspace-wallet-content is-redeem wallet-redeem-theater">
                            <section className="wallet-redeem-hero" aria-label="兑换码核销区">
                                <div className="wallet-redeem-hero-head">
                                    <div className="wallet-redeem-hero-title">
                                        <span className="wallet-redeem-hero-icon" aria-hidden="true">
                                            <TicketCheck className="size-5" />
                                        </span>
                                        <div>
                                            <h3>兑换码中心</h3>
                                            <p>支持兑换积分卡、云端存储容量卡与 VIP 会员卡；复制卡密后粘贴到下方即可自动提取并立即到账</p>
                                        </div>
                                    </div>
                                    <div className="wallet-redeem-perks" aria-label="支持的兑换权益">
                                        <span>
                                            <Coins className="size-3.5" />
                                            创作积分
                                        </span>
                                        <span>
                                            <HardDrive className="size-3.5" />
                                            云端容量
                                        </span>
                                        <span>
                                            <Crown className="size-3.5" />
                                            会员卡
                                        </span>
                                    </div>
                                </div>

                                <div className="wallet-redeem-steps" role="note" aria-label="兑换使用步骤提示">
                                    <span className="wallet-redeem-step">
                                        <i>1</i>
                                        在下方选择套餐并付款购买兑换码
                                    </span>
                                    <span className="wallet-redeem-step-arrow" aria-hidden="true">
                                        →
                                    </span>
                                    <span className="wallet-redeem-step">
                                        <i>2</i>
                                        复制付款成功页显示的 32 位兑换码
                                    </span>
                                    <span className="wallet-redeem-step-arrow" aria-hidden="true">
                                        →
                                    </span>
                                    <span className="wallet-redeem-step is-highlight">
                                        <i>3</i>
                                        点「一键粘贴并兑换」或直接 Ctrl+V 粘贴即自动秒兑
                                    </span>
                                </div>

                                <div className="wallet-redeem-input-bar">
                                    <Input
                                        ref={redeemInputRef}
                                        size="large"
                                        allowClear
                                        value={code}
                                        maxLength={128}
                                        placeholder="购买完兑换码后，在此输入或直接 Ctrl+V 粘贴（自动提取 32 位卡密并立即兑换）"
                                        onPaste={handleRedeemPaste}
                                        onChange={(event) => {
                                            const raw = event.target.value;
                                            const extracted = extractRedeemCode(raw);
                                            setCode(extracted || raw.replace(/\s/g, ""));
                                        }}
                                        onPressEnter={() => void redeemByCode()}
                                    />
                                    <Button
                                        size="large"
                                        className={pasteAttention ? "wallet-redeem-paste-btn is-attention" : "wallet-redeem-paste-btn"}
                                        icon={<ClipboardPaste className="size-4" />}
                                        loading={redeeming}
                                        onClick={() => {
                                            setPasteAttention(false);
                                            void handleClipboardPasteAndRedeem();
                                        }}
                                    >
                                        一键粘贴并兑换
                                    </Button>
                                    <Button size="large" type="primary" loading={redeeming} disabled={extractRedeemCode(code).length !== 32 && code.trim().length !== 32} onClick={() => void redeemByCode()}>
                                        {t("account.wallet.redeemSubmit")}
                                    </Button>
                                </div>

                                {lastRedeemNotice ? (
                                    <div className="wallet-redeem-success-banner" role="status">
                                        <CheckCircle2 className="size-4 shrink-0" />
                                        <span>{lastRedeemNotice}</span>
                                    </div>
                                ) : null}
                            </section>

                            {redeemPurchaseUrl ? (
                                <section className="wallet-redeem-shop" aria-label="自助选购兑换码">
                                    <header className="wallet-redeem-shop-bar">
                                        <div className="wallet-redeem-shop-title">
                                            <Zap className="size-4" aria-hidden="true" />
                                            <strong>
                                                卡密选购
                                                {shopCatalog?.supported ? <em className="wallet-redeem-shop-count">{shopCatalog.totalGoods}</em> : null}
                                            </strong>
                                            <span>点击商品将在新窗口打开付款，付完复制卡密回到上方即自动秒兑</span>
                                        </div>
                                        <div className="wallet-redeem-shop-actions">
                                            {shopCatalog?.supported ? (
                                                <label className="wallet-redeem-shop-search">
                                                    <Search className="size-3.5" aria-hidden="true" />
                                                    <input type="search" value={shopKeyword} placeholder="搜索商品…" aria-label="搜索兑换码商品" onChange={(event) => setShopKeyword(event.target.value)} />
                                                </label>
                                            ) : null}
                                            <button type="button" className="wallet-redeem-shop-btn" disabled={shopRefreshing || redeemShopQuery.isFetching} onClick={() => void handleRefreshShop()}>
                                                <RefreshCw className={`size-3.5${shopRefreshing || redeemShopQuery.isFetching ? " motion-safe:animate-spin" : ""}`} />
                                                <span>刷新库存</span>
                                            </button>
                                            <a
                                                className="wallet-redeem-shop-btn is-link"
                                                href={redeemPurchaseUrl}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                onClick={() => {
                                                    awaitingShopReturnRef.current = true;
                                                }}
                                            >
                                                <ExternalLink className="size-3.5" />
                                                <span>订单查询 / 完整店铺</span>
                                            </a>
                                        </div>
                                    </header>

                                    <div className="wallet-redeem-catalog-body">
                                        {redeemShopQuery.isLoading && !shopCatalog ? (
                                            <div className="wallet-redeem-catalog-loading">
                                                <div className="wallet-redeem-cats">
                                                    {Array.from({ length: 5 }).map((_, index) => (
                                                        <div key={index} className="wallet-redeem-cat-skeleton" />
                                                    ))}
                                                </div>
                                                <div className="wallet-redeem-goods-grid">
                                                    {Array.from({ length: 4 }).map((_, index) => (
                                                        <div key={index} className="wallet-redeem-good-skeleton" />
                                                    ))}
                                                </div>
                                            </div>
                                        ) : shopCatalog?.supported ? (
                                            <>
                                                {shopCatalog.categories.length > 0 ? (
                                                    <div className="wallet-redeem-cats" role="tablist" aria-label="商品分类">
                                                        {shopCatalog.categories.map((cat) => {
                                                            const active = shopCategoryId === cat.id;
                                                            return (
                                                                <button key={cat.id} type="button" role="tab" aria-selected={active} className={`wallet-redeem-cat-card${active ? " is-active" : ""}`} onClick={() => setShopCategoryId(cat.id)}>
                                                                    <span className="wallet-redeem-cat-name">{cat.name}</span>
                                                                    <span className="wallet-redeem-cat-meta">共 {cat.goodsCount} 种商品</span>
                                                                    {active ? (
                                                                        <span className="wallet-redeem-cat-check" aria-hidden="true">
                                                                            <Check className="size-3" />
                                                                        </span>
                                                                    ) : null}
                                                                </button>
                                                            );
                                                        })}
                                                    </div>
                                                ) : null}

                                                <div className="wallet-redeem-goods-section">
                                                    <div className="wallet-redeem-goods-heading">
                                                        <span>选择商品</span>
                                                        <small>点击任意商品将在新窗口直达付款页</small>
                                                    </div>

                                                    {filteredShopGoods.length > 0 ? (
                                                        <div className="wallet-redeem-goods-grid">
                                                            {filteredShopGoods.map((good) => (
                                                                <a key={good.key} href={good.link} target="_blank" rel="noopener noreferrer" className={`wallet-redeem-good-card${good.inStock ? "" : " is-soldout"}`} onClick={() => handleOpenGood(good)}>
                                                                    <div className="wallet-redeem-good-top">
                                                                        {good.categoryName ? <span className="wallet-redeem-good-cat">{good.categoryName}</span> : <span />}
                                                                        <span className={`wallet-redeem-good-stock${good.inStock ? (good.stockCount <= 5 ? " is-low" : " is-ok") : " is-empty"}`}>{good.stockLabel}</span>
                                                                    </div>
                                                                    <div className="wallet-redeem-good-name" title={good.name}>
                                                                        {good.name}
                                                                    </div>
                                                                    {good.description && good.description !== good.name ? (
                                                                        <p className="wallet-redeem-good-desc" title={good.description}>
                                                                            {good.description}
                                                                        </p>
                                                                    ) : null}
                                                                    <div className="wallet-redeem-good-foot">
                                                                        <div className="wallet-redeem-good-price">
                                                                            <i>¥</i>
                                                                            <strong>{formatShopPrice(good.price)}</strong>
                                                                            {good.marketPrice && good.marketPrice > good.price ? <s>¥{formatShopPrice(good.marketPrice)}</s> : null}
                                                                        </div>
                                                                        <span className="wallet-redeem-good-buy">
                                                                            {good.inStock ? "新窗口购买" : "查看详情"}
                                                                            <ArrowUpRight className="size-3.5" />
                                                                        </span>
                                                                    </div>
                                                                </a>
                                                            ))}
                                                        </div>
                                                    ) : (
                                                        <div className="wallet-redeem-catalog-empty">
                                                            <ShoppingBag className="size-6 opacity-45" />
                                                            <strong>该分类下暂无匹配商品</strong>
                                                            <p>可切换其他分类、清空搜索词，或点击右上角「订单查询 / 完整店铺」查看全部商品。</p>
                                                        </div>
                                                    )}
                                                </div>
                                            </>
                                        ) : (
                                            <div className="wallet-redeem-catalog-fallback">
                                                <ShoppingBag className="size-7 text-sky-400" />
                                                <strong>{redeemShopQuery.isError ? "暂时无法同步发卡商品目录" : "前往发卡店铺自助购买兑换码"}</strong>
                                                <p>
                                                    {redeemShopQuery.isError
                                                        ? "网络短暂波动，您可以点击刷新重试，或直接在新窗口打开店铺下单；付完复制卡密回到上方粘贴即可秒兑。"
                                                        : "点击下方按钮将在新窗口打开发卡店铺，购买完成后复制 32 位兑换码回到上方输入框粘贴即可立即到账。"}
                                                </p>
                                                <div className="wallet-redeem-fallback-actions">
                                                    {redeemShopQuery.isError ? (
                                                        <Button onClick={() => void handleRefreshShop()} loading={shopRefreshing}>
                                                            重新加载商品
                                                        </Button>
                                                    ) : null}
                                                    <a
                                                        href={redeemPurchaseUrl}
                                                        target="_blank"
                                                        rel="noopener noreferrer"
                                                        className="wallet-redeem-fallback-cta"
                                                        onClick={() => {
                                                            awaitingShopReturnRef.current = true;
                                                        }}
                                                    >
                                                        <span>新窗口打开店铺购买</span>
                                                        <ExternalLink className="size-4" />
                                                    </a>
                                                </div>
                                            </div>
                                        )}
                                    </div>
                                </section>
                            ) : (
                                <div className="wallet-redeem-shop-empty">
                                    <TicketCheck className="size-6 opacity-50" />
                                    <strong>暂未配置兑换码购买链接</strong>
                                    <p>管理员可在后台「兑换码管理」或「站点及外观」里填写发卡店铺链接，配置后将自动抓取商品并在此展示。</p>
                                </div>
                            )}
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
