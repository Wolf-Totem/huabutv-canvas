import { useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Input } from "antd";
import { ArrowUpRight, Check, CheckCircle2, Copy, CreditCard, ExternalLink, Loader2, Minus, Plus, RefreshCw, Search, ShoppingBag, TicketCheck, Zap } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { AlipayBrandIcon, QqBrandIcon, WechatBrandIcon } from "@/components/payment-brand-icons";
import { PaymentCheckoutCode } from "@/components/payment-checkout-code";
import { AppModal } from "@/components/ui/product/app-modal";
import { formatRedeemSuccessMessage } from "@/lib/redeem-code";
import { createRedeemShopOrder, getRedeemShopCatalog, queryRedeemShopOrder, type RedeemShopChannel, type RedeemShopGood, type RedeemShopOrderView } from "@/services/api/wallet";
import { useUserStore } from "@/stores/use-user-store";

function formatShopPrice(price: number) {
    if (!Number.isFinite(price)) return "0";
    return Number.isInteger(price) ? String(price) : price.toFixed(2).replace(/\.?0+$/, "");
}

function renderChannelIcon(brand?: string) {
    if (brand === "alipay") return <AlipayBrandIcon className="size-4 text-[#1677ff]" />;
    if (brand === "wechat") return <WechatBrandIcon className="size-4 text-[#07c160]" />;
    if (brand === "qq") return <QqBrandIcon className="size-4 text-[#12b7f5]" />;
    return <CreditCard className="size-4 text-sky-400" />;
}

export function WorkspaceRedeemShop({
    open,
    redeemPurchaseUrl,
    onAwaitingExternalReturn,
    onOrderAutoRedeemed,
    onFillCode,
}: {
    open: boolean;
    redeemPurchaseUrl: string;
    onAwaitingExternalReturn: () => void;
    onOrderAutoRedeemed: (order: RedeemShopOrderView) => Promise<void> | void;
    onFillCode: (code: string) => void;
}) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const currentUser = useUserStore((state) => state.user);

    const [shopCategoryId, setShopCategoryId] = useState<number>(0);
    const [shopKeyword, setShopKeyword] = useState("");
    const [shopRefreshing, setShopRefreshing] = useState(false);

    const [selectedGoodKey, setSelectedGoodKey] = useState("");
    const [quantity, setQuantity] = useState(1);
    const [selectedChannelId, setSelectedChannelId] = useState<number>(0);
    const [customContact, setCustomContact] = useState("");

    const [creatingOrder, setCreatingOrder] = useState(false);
    const [activeOrder, setActiveOrder] = useState<RedeemShopOrderView | null>(null);
    const [checkoutOpen, setCheckoutOpen] = useState(false);
    const [pollingManual, setPollingManual] = useState(false);
    const settledTradeNoRef = useRef("");
    const onAutoRedeemedRef = useRef(onOrderAutoRedeemed);
    onAutoRedeemedRef.current = onOrderAutoRedeemed;

    const redeemShopQuery = useQuery({
        queryKey: ["wallet-redeem-shop", redeemPurchaseUrl],
        queryFn: async () => (await getRedeemShopCatalog(false)).catalog,
        enabled: open && Boolean(redeemPurchaseUrl),
        staleTime: 45_000,
        retry: 1,
    });
    const shopCatalog = redeemShopQuery.data;

    const filteredShopGoods = useMemo(() => {
        const list = shopCatalog?.goods || [];
        const needle = shopKeyword.trim().toLowerCase();
        return list.filter((item) => {
            if (shopCategoryId !== 0 && item.categoryId !== shopCategoryId) return false;
            if (!needle) return true;
            return item.name.toLowerCase().includes(needle) || (item.categoryName || "").toLowerCase().includes(needle) || (item.description || "").toLowerCase().includes(needle);
        });
    }, [shopCatalog?.goods, shopCategoryId, shopKeyword]);

    const selectedGood = useMemo<RedeemShopGood | undefined>(() => {
        const list = shopCatalog?.goods || [];
        return list.find((item) => item.key === selectedGoodKey) || filteredShopGoods.find((item) => item.inStock) || list.find((item) => item.inStock) || list[0];
    }, [shopCatalog?.goods, filteredShopGoods, selectedGoodKey]);

    const channels = shopCatalog?.channels || [];
    const selectedChannel = useMemo<RedeemShopChannel | undefined>(() => {
        return channels.find((ch) => ch.id === selectedChannelId) || channels[0];
    }, [channels, selectedChannelId]);

    // 首次拉到目录或渠道变化时，自动默认选中首款有货套餐与首个支付渠道，实现一键直付。
    useEffect(() => {
        if (!shopCatalog?.supported) return;
        if (!selectedGoodKey || !shopCatalog.goods.some((g) => g.key === selectedGoodKey)) {
            const first = shopCatalog.goods.find((g) => g.inStock) || shopCatalog.goods[0];
            if (first) {
                setSelectedGoodKey(first.key);
                setQuantity(Math.max(1, first.limitCount || 1));
            }
        }
        if ((!selectedChannelId || !shopCatalog.channels.some((c) => c.id === selectedChannelId)) && shopCatalog.channels.length > 0) {
            setSelectedChannelId(shopCatalog.channels[0].id);
        }
    }, [shopCatalog, selectedGoodKey, selectedChannelId]);

    const minQty = Math.max(1, selectedGood?.limitCount || 1);
    const maxQty = selectedGood?.stockCount && selectedGood.stockCount > 0 ? Math.min(50, selectedGood.stockCount) : 50;
    const totalPrice = (selectedGood?.price || 0) * quantity;

    const needsContactInput = useMemo(() => {
        const fmt = (selectedGood?.contactFormat || "").toLowerCase();
        if (fmt === "email" && !currentUser?.email) return "请输入接收查单的邮箱地址";
        if ((fmt === "mobile" || fmt === "phone") && !currentUser?.phone) return "请输入接收查单的手机号";
        return "";
    }, [selectedGood?.contactFormat, currentUser?.email, currentUser?.phone]);

    const handleSelectGood = (good: RedeemShopGood) => {
        setSelectedGoodKey(good.key);
        setQuantity(Math.max(1, good.limitCount || 1));
    };

    const handleRefreshShop = async () => {
        if (shopRefreshing) return;
        setShopRefreshing(true);
        try {
            const res = await getRedeemShopCatalog(true);
            queryClient.setQueryData(["wallet-redeem-shop", redeemPurchaseUrl], res.catalog);
            message.success("已同步最新商品分类、价格与库存");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "刷新发卡商品失败，请稍后重试");
        } finally {
            setShopRefreshing(false);
        }
    };

    const pollOrderOnce = useCallback(
        async (tradeNo: string, manual = false) => {
            if (manual) setPollingManual(true);
            try {
                const res = await queryRedeemShopOrder(tradeNo);
                const next = res.order;
                setActiveOrder(next);
                if (next.status === "paid") {
                    if (settledTradeNoRef.current !== next.tradeNo) {
                        settledTradeNoRef.current = next.tradeNo;
                        await onAutoRedeemedRef.current(next);
                    }
                    if (manual) message.success(next.redeemedCount > 0 ? "支付已确认，权益已自动兑换到账！" : "支付已确认，请查收卡密");
                } else if (manual) {
                    message.info("暂未检测到到账，如刚完成付款请稍等 2 秒再点一次");
                }
            } catch (error) {
                if (manual) message.error(error instanceof Error ? error.message : "查单失败，请稍后再试");
            } finally {
                if (manual) setPollingManual(false);
            }
        },
        [message],
    );

    // 弹窗打开且未支付时，每 2.5 秒自动查单，一旦付完立刻自动拉卡并核销到账。
    useEffect(() => {
        if (!checkoutOpen || !activeOrder || activeOrder.status !== "pending") return;
        const timer = window.setInterval(() => {
            void pollOrderOnce(activeOrder.tradeNo, false);
        }, 2500);
        return () => window.clearInterval(timer);
    }, [checkoutOpen, activeOrder, pollOrderOnce]);

    const handleStartOnlinePay = async () => {
        if (creatingOrder || !selectedGood) return;
        if (!selectedGood.inStock) {
            message.warning("当前套餐暂时缺货，请选择其他套餐");
            return;
        }
        if (!selectedChannel) {
            window.open(selectedGood.link, "_blank", "noopener,noreferrer");
            onAwaitingExternalReturn();
            return;
        }
        if (needsContactInput && !customContact.trim()) {
            message.warning(needsContactInput);
            return;
        }
        setCreatingOrder(true);
        try {
            const res = await createRedeemShopOrder({
                goodsKey: selectedGood.key,
                quantity,
                channelId: selectedChannel.id,
                contact: customContact.trim() || undefined,
            });
            const order = res.order;
            setActiveOrder(order);
            setCheckoutOpen(true);
            if (order.status === "paid") {
                if (settledTradeNoRef.current !== order.tradeNo) {
                    settledTradeNoRef.current = order.tradeNo;
                    await onAutoRedeemedRef.current(order);
                }
                return;
            }
            // 若未能提取站内二维码（如支付宝网页收银台），自动弹出收银台窗口并由本页持续监听自动核销。
            if (!order.qrCode && order.payUrl) {
                const win = window.open(order.payUrl, "_blank", "noopener,noreferrer");
                if (!win) {
                    message.info("浏览器拦截了自动弹出的支付窗口，请点击弹窗中的「前往支付收银台」按钮完成付款");
                }
            }
        } catch (error) {
            message.error(error instanceof Error ? error.message : "创建在线支付订单失败，请重试或点击新窗口购买");
        } finally {
            setCreatingOrder(false);
        }
    };

    const copyText = async (text: string) => {
        try {
            await navigator.clipboard.writeText(text);
            message.success("卡密已复制");
        } catch {
            message.error("复制失败，请手动选中复制");
        }
    };

    if (!redeemPurchaseUrl) {
        return (
            <div className="wallet-redeem-shop-empty">
                <TicketCheck className="size-6 opacity-50" />
                <strong>暂未配置发卡店铺链接</strong>
                <p>管理员可在后台「兑换码管理」或「站点及外观」里填写发卡店铺链接，配置后会自动实时同步全部分类、商品与在线支付方式。</p>
            </div>
        );
    }

    return (
        <>
            <section className="wallet-redeem-shop" aria-label="在线选购套餐并自动兑换">
                <header className="wallet-redeem-shop-bar">
                    <div className="wallet-redeem-shop-title">
                        <Zap className="size-4" aria-hidden="true" />
                        <strong>
                            在线选购套餐
                            {shopCatalog?.supported ? <em className="wallet-redeem-shop-count">{shopCatalog.totalGoods}</em> : null}
                        </strong>
                        <span>发卡站新增分类与金额自动同步；选中下方套餐可直接在线支付并自动兑换到账</span>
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
                        <a className="wallet-redeem-shop-btn is-link" href={redeemPurchaseUrl} target="_blank" rel="noopener noreferrer" onClick={onAwaitingExternalReturn}>
                            <ExternalLink className="size-3.5" />
                            <span>订单查询 / 原店铺</span>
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
                                    <span>选择套餐</span>
                                    <small>点选卡片后可在底部直接选择支付宝 / 微信在线付款，也可点右上角小箭头在新窗口打开原页</small>
                                </div>

                                {filteredShopGoods.length > 0 ? (
                                    <div className="wallet-redeem-goods-grid">
                                        {filteredShopGoods.map((good) => {
                                            const isSelected = selectedGood?.key === good.key;
                                            return (
                                                <div
                                                    key={good.key}
                                                    role="button"
                                                    tabIndex={0}
                                                    aria-pressed={isSelected}
                                                    className={`wallet-redeem-good-card${isSelected ? " is-selected" : ""}${good.inStock ? "" : " is-soldout"}`}
                                                    onClick={() => handleSelectGood(good)}
                                                    onKeyDown={(event) => {
                                                        if (event.key === "Enter" || event.key === " ") {
                                                            event.preventDefault();
                                                            handleSelectGood(good);
                                                        }
                                                    }}
                                                >
                                                    <div className="wallet-redeem-good-top">
                                                        {good.categoryName ? <span className="wallet-redeem-good-cat">{good.categoryName}</span> : <span />}
                                                        <div className="wallet-redeem-good-top-right">
                                                            <span className={`wallet-redeem-good-stock${good.inStock ? (good.stockCount <= 5 ? " is-low" : " is-ok") : " is-empty"}`}>{good.stockLabel}</span>
                                                            <a
                                                                href={good.link}
                                                                target="_blank"
                                                                rel="noopener noreferrer"
                                                                className="wallet-redeem-good-ext"
                                                                title="在新窗口打开原商品页"
                                                                aria-label={`在新窗口打开 ${good.name}`}
                                                                onClick={(event) => {
                                                                    event.stopPropagation();
                                                                    onAwaitingExternalReturn();
                                                                }}
                                                            >
                                                                <ArrowUpRight className="size-3.5" />
                                                            </a>
                                                        </div>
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
                                                        <span className={`wallet-redeem-good-buy${isSelected ? " is-selected" : ""}`}>
                                                            {isSelected ? (
                                                                <>
                                                                    <Check className="size-3.5" />
                                                                    <span>已选中</span>
                                                                </>
                                                            ) : good.inStock ? (
                                                                <span>选择此套餐</span>
                                                            ) : (
                                                                <span>暂时缺货</span>
                                                            )}
                                                        </span>
                                                    </div>
                                                </div>
                                            );
                                        })}
                                    </div>
                                ) : (
                                    <div className="wallet-redeem-catalog-empty">
                                        <ShoppingBag className="size-6 opacity-45" />
                                        <strong>该分类下暂无匹配商品</strong>
                                        <p>可切换其他分类、清空搜索词，或点击右上角「订单查询 / 原店铺」查看全部商品。</p>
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
                                <a href={redeemPurchaseUrl} target="_blank" rel="noopener noreferrer" className="wallet-redeem-fallback-cta" onClick={onAwaitingExternalReturn}>
                                    <span>新窗口打开店铺购买</span>
                                    <ExternalLink className="size-4" />
                                </a>
                            </div>
                        </div>
                    )}
                </div>

                {/* 底部原生收银台结算条：选数量 + 切换支付宝/微信 + 一键在线支付并自动兑换 */}
                {shopCatalog?.supported && selectedGood ? (
                    <footer className="wallet-redeem-checkout-bar" aria-label="在线支付结算栏">
                        <div className="wallet-redeem-checkout-summary">
                            <div className="wallet-redeem-checkout-selected">
                                <strong title={selectedGood.name}>{selectedGood.name}</strong>
                                <span>单价 ¥{formatShopPrice(selectedGood.price)}</span>
                            </div>
                            <div className="wallet-redeem-qty-stepper" aria-label="购买数量">
                                <button type="button" disabled={quantity <= minQty || creatingOrder} aria-label="减少数量" onClick={() => setQuantity((q) => Math.max(minQty, q - 1))}>
                                    <Minus className="size-3.5" />
                                </button>
                                <span>{quantity}</span>
                                <button type="button" disabled={quantity >= maxQty || creatingOrder} aria-label="增加数量" onClick={() => setQuantity((q) => Math.min(maxQty, q + 1))}>
                                    <Plus className="size-3.5" />
                                </button>
                            </div>
                            {needsContactInput ? <Input size="small" className="wallet-redeem-contact-input" value={customContact} placeholder={needsContactInput} maxLength={80} onChange={(event) => setCustomContact(event.target.value)} /> : null}
                        </div>

                        <div className="wallet-redeem-checkout-pay">
                            {channels.length > 0 ? (
                                <div className="wallet-redeem-channel-pills" role="radiogroup" aria-label="支付方式">
                                    {channels.map((ch) => {
                                        const active = selectedChannel?.id === ch.id;
                                        return (
                                            <button key={ch.id} type="button" role="radio" aria-checked={active} className={`wallet-redeem-channel-pill${active ? " is-active" : ""}`} onClick={() => setSelectedChannelId(ch.id)}>
                                                {renderChannelIcon(ch.brand)}
                                                <span>{ch.name}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : null}

                            <div className="wallet-redeem-checkout-total">
                                <span>实付</span>
                                <strong>¥{formatShopPrice(totalPrice)}</strong>
                            </div>

                            <Button type="primary" size="large" className="wallet-redeem-pay-cta" loading={creatingOrder} disabled={!selectedGood.inStock} onClick={() => void handleStartOnlinePay()}>
                                {channels.length > 0 ? "立即支付并自动兑换" : "前往新窗口购买"}
                            </Button>
                        </div>
                    </footer>
                ) : null}
            </section>

            {/* 站内支付监听与自动核销弹窗 */}
            <AppModal
                open={checkoutOpen && Boolean(activeOrder)}
                title={activeOrder?.status === "paid" ? "支付成功 · 已自动处理兑换" : `在线支付 · ${activeOrder?.channelName || "发卡收银台"}`}
                footer={null}
                width={480}
                centered
                destroyOnHidden
                onCancel={() => setCheckoutOpen(false)}
                rootClassName="wallet-redeem-pay-modal"
            >
                {activeOrder ? (
                    activeOrder.status === "paid" ? (
                        <div className="wallet-redeem-pay-result">
                            <div className="wallet-redeem-pay-result-head">
                                <span className="wallet-redeem-pay-result-icon">
                                    <CheckCircle2 className="size-7" />
                                </span>
                                <strong>{activeOrder.redeemedCount > 0 ? `已为您自动兑换 ${activeOrder.redeemedCount} 张卡密并实时到账！` : "支付已完成，请查收下方卡密"}</strong>
                                <p>
                                    订单号：{activeOrder.tradeNo} · {activeOrder.goodsName} × {activeOrder.quantity}（¥{formatShopPrice(activeOrder.totalAmount)}）
                                </p>
                            </div>

                            <div className="wallet-redeem-delivered-list">
                                {(activeOrder.cards || []).map((card, index) => (
                                    <div key={`${card.raw}-${index}`} className={`wallet-redeem-delivered-item${card.redeemed ? " is-redeemed" : ""}`}>
                                        <div className="wallet-redeem-delivered-top">
                                            <span className="wallet-redeem-delivered-badge">{card.redeemed ? "已自动核销到账" : "待手动处理"}</span>
                                            <div className="wallet-redeem-delivered-actions">
                                                <button type="button" onClick={() => void copyText(card.code || card.raw)}>
                                                    <Copy className="size-3" />
                                                    <span>复制</span>
                                                </button>
                                                {!card.redeemed && card.code ? (
                                                    <button
                                                        type="button"
                                                        onClick={() => {
                                                            onFillCode(card.code!);
                                                            setCheckoutOpen(false);
                                                        }}
                                                    >
                                                        <span>填入兑换</span>
                                                    </button>
                                                ) : null}
                                            </div>
                                        </div>
                                        <code className="wallet-redeem-delivered-code">{card.raw}</code>
                                        <div className="wallet-redeem-delivered-msg">{card.redeemed ? formatRedeemSuccessMessage(card.reward) : card.message || "已为您保留原始卡密"}</div>
                                    </div>
                                ))}
                            </div>

                            <Button type="primary" block size="large" onClick={() => setCheckoutOpen(false)}>
                                完成并返回
                            </Button>
                        </div>
                    ) : (
                        <div className="wallet-redeem-pay-pending">
                            <div className="wallet-redeem-pay-order-meta">
                                <div>
                                    <span>选购套餐</span>
                                    <strong>
                                        {activeOrder.goodsName} × {activeOrder.quantity}
                                    </strong>
                                </div>
                                <div>
                                    <span>应付金额</span>
                                    <strong className="is-amount">¥{formatShopPrice(activeOrder.totalAmount)}</strong>
                                </div>
                                <div>
                                    <span>支付方式</span>
                                    <strong className="inline-flex items-center gap-1.5">
                                        {renderChannelIcon(activeOrder.channelBrand)}
                                        {activeOrder.channelName || "在线支付"}
                                    </strong>
                                </div>
                                <div>
                                    <span>订单编号</span>
                                    <code className="text-xs opacity-80">{activeOrder.tradeNo}</code>
                                </div>
                            </div>

                            {activeOrder.qrCode ? (
                                <div className="wallet-redeem-pay-qr-box">
                                    <PaymentCheckoutCode value={activeOrder.qrCode} />
                                    <p>请使用 {activeOrder.channelName || "支付宝/微信"} 扫描上方二维码完成付款</p>
                                </div>
                            ) : (
                                <div className="wallet-redeem-pay-redirect-box">
                                    <Loader2 className="size-6 text-sky-400 motion-safe:animate-spin" />
                                    <strong>请在新打开的收银台页面完成付款</strong>
                                    <p>支付成功后本窗口会自动检测到账并立即为您核销卡密，全程无需手动复制粘贴。</p>
                                    {activeOrder.payUrl ? (
                                        <a href={activeOrder.payUrl} target="_blank" rel="noopener noreferrer" className="wallet-redeem-fallback-cta">
                                            <span>前往支付收银台</span>
                                            <ExternalLink className="size-4" />
                                        </a>
                                    ) : null}
                                </div>
                            )}

                            <div className="wallet-redeem-pay-status-line">
                                <Loader2 className="size-3.5 text-sky-400 motion-safe:animate-spin" />
                                <span>系统正在每 2.5 秒自动检测付款状态，付完立刻自动兑换到账…</span>
                            </div>

                            <div className="wallet-redeem-pay-modal-actions">
                                <Button block size="large" type="primary" loading={pollingManual} onClick={() => void pollOrderOnce(activeOrder.tradeNo, true)}>
                                    我已完成付款，立即核销
                                </Button>
                                {activeOrder.qrCode && activeOrder.payUrl ? (
                                    <Button block href={activeOrder.payUrl} target="_blank" rel="noopener noreferrer" icon={<ExternalLink className="size-3.5" />}>
                                        网页版收银台打开
                                    </Button>
                                ) : null}
                            </div>
                        </div>
                    )
                ) : null}
            </AppModal>
        </>
    );
}
