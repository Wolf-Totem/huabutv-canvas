import { Button, Skeleton } from "antd";
import { Check, CircleAlert, Coins, Crown, FolderOpen, Gift, HardDrive, ShieldCheck, Sparkles } from "lucide-react";
import { MembershipSchedule } from "@/components/payment/membership";
import type { MembershipStatus } from "@/services/api/membership";
import { paymentOrderGrantLabel } from "@/lib/payment-order-grant";
import { useEffect, useMemo, useState } from "react";
import { Trans, useTranslation } from "react-i18next";

import { PaymentBrandIcon } from "@/components/payment-brand-icons";
import { formatCredits } from "@/constant/credits";
import { currentLocale, translate } from "@/i18n";
import { accountStorageMeter, accountStorageStateMessage, formatStorageCapacity, formatStorageDate, formatStorageDuration } from "@/lib/account-storage-usage";
import { estimatePaymentCharge, type PaymentOption } from "@/lib/payment-options";
import { cn } from "@/lib/utils";
import { formatPaymentAmount, type TopupProduct, type TopupProductKind } from "@/services/api/payments";
import type { AccountFileStorageUsage } from "@/services/api/resources";
import { storageGrantActive, type UserStorageGrant } from "@/services/api/storage-grants";

import "./workspace-wallet-topup.css";

export type TopupCategory = "all" | TopupProductKind;

const KIND_META: Record<TopupProductKind, { key: string; icon: typeof Coins; title: string; subtitle: string }> = {
    credits: {
        key: "account.wallet.topup.kinds.credits",
        icon: Coins,
        title: "创作积分",
        subtitle: "全站图片、视频、短剧与 Agent 通用，按实际用量结算，永久有效",
    },
    storage: {
        key: "account.wallet.topup.kinds.storage",
        icon: HardDrive,
        title: "云端存储空间",
        subtitle: "高速 R2 云端资产与工程文件扩容，支付成功后立即生效",
    },
    membership: {
        key: "membership",
        icon: Crown,
        title: "会员特权方案",
        subtitle: "专属模型折扣与高并发权益，搭配积分使用更省心",
    },
};

const SALE_TIME_FORMAT: Intl.DateTimeFormatOptions = { hour12: false, month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" };

function productAvailability(product: TopupProduct) {
    if (product.saleStatus === "upcoming") return translate("account.wallet.topup.startsAt", { time: product.saleStartAt ? new Date(product.saleStartAt).toLocaleString(currentLocale(), SALE_TIME_FORMAT) : translate("account.wallet.topup.tbd") });
    if (product.saleStatus === "ended") return translate("account.wallet.topup.ended");
    if (product.saleStatus === "sold_out") return translate("account.wallet.topup.soldOut");
    if (product.saleStrategy === "inventory") return translate("account.wallet.topup.stockRemaining", { count: product.stockRemaining ?? 0 });
    if (product.saleStrategy === "periodic") return translate("account.wallet.topup.periodicLimit", { days: product.periodDays, limit: product.periodPurchaseLimit });
    if (product.saleStrategy === "timed" && product.saleEndAt) return translate("account.wallet.topup.endsAt", { time: new Date(product.saleEndAt).toLocaleString(currentLocale(), SALE_TIME_FORMAT) });
    return "";
}

function paymentOptionBrandLabel(option: PaymentOption) {
    if (option.icon === "brand:alipay" || option.providerId === "alipay-page-pay" || option.providerId === "official-payment-alipay-page") return "支付宝";
    if (option.icon === "brand:wechat-pay" || option.providerId === "wechat-native" || option.providerId === "official-payment-wechat-native") return "微信支付";
    if (option.icon === "brand:qq-pay") return "QQ 钱包";
    if (option.icon === "brand:usdt") return "USDT";
    if (option.providerId === "zhifufm-pay" || option.providerId === "official-payment-zhifufm") return "支付 FM";
    return option.name;
}

/** 选中商品的权益摘要，结算栏与卡片共用。 */
export function topupProductValue(product: TopupProduct) {
    if (product.kind === "membership") {
        if (product.creditsMicrocredits > 0) return paymentOrderGrantLabel({ ...product, productKind: product.kind });
        return [translate("membership.duration", { days: product.membershipDays }), translate("membership.access", { group: product.membershipGroup })].join(" · ");
    }
    return product.kind === "storage" ? `+${formatStorageCapacity(product.storageBytes)}` : translate("account.wallet.topup.creditsValue", { amount: formatCredits(product.creditsMicrocredits, 6) });
}

function formatTheaterPrice(amountFen: number, currency: string) {
    const symbol = currency === "USD" ? "$" : "¥";
    const yuan = amountFen / 100;
    const formatted = Number.isInteger(yuan) ? yuan.toLocaleString("zh-CN") : yuan.toFixed(2);
    return { symbol, formatted };
}

function planCornerTag(product: TopupProduct, index: number, total: number) {
    const availability = productAvailability(product);
    if (availability) return availability;
    if (product.kind === "storage") return formatStorageDuration(product.storageDurationDays);
    if (product.kind === "credits") {
        if (total >= 4 && index === 2) return "热门选择";
        if (total >= 6 && index === 5) return "高阶推荐";
        if (total >= 4 && index === total - 1) return "工作室专享";
        if (index === 0) return "轻量体验";
        return "全模型通用";
    }
    return translate("membership.duration", { days: product.membershipDays });
}

function creditUnitHint(product: TopupProduct) {
    if (product.description?.trim()) return product.description.trim();
    if (product.kind === "credits" && product.creditsMicrocredits > 0 && product.amountFen > 0) {
        const credits = product.creditsMicrocredits / 1_000_000;
        const perCredit = product.amountFen / 100 / credits;
        const symbol = product.currency === "USD" ? "$" : "¥";
        return `折合 ${symbol}${perCredit.toFixed(2)} / 积分 · 永久有效 · 全模型通用`;
    }
    if (product.kind === "storage") {
        return `${formatStorageDuration(product.storageDurationDays)}有效期 · 支持工程与素材自动扩容`;
    }
    return "支付成功后自动到账，支持全平台功能使用";
}

function TheaterProductCard({
    product,
    index,
    total,
    selected,
    canQuickPay,
    creating,
    onSelect,
    onQuickPay,
}: {
    product: TopupProduct;
    index: number;
    total: number;
    selected: boolean;
    canQuickPay: boolean;
    creating: boolean;
    onSelect: () => void;
    onQuickPay: () => void;
}) {
    const badge = planCornerTag(product, index, total);
    const { symbol, formatted } = formatTheaterPrice(product.amountFen, product.currency);
    const heroValue = product.kind === "storage" ? `+${formatStorageCapacity(product.storageBytes)}` : formatCredits(product.creditsMicrocredits, 6);
    const heroUnit = product.kind === "storage" ? "云端空间" : "积分";

    return (
        <div
            role="button"
            tabIndex={product.canPurchase ? 0 : -1}
            className={cn("wallet-theater-card", `is-${product.kind}`, selected && "is-selected", !product.canPurchase && "is-disabled")}
            aria-pressed={selected}
            aria-disabled={!product.canPurchase}
            onClick={() => {
                if (product.canPurchase) onSelect();
            }}
            onKeyDown={(event) => {
                if (!product.canPurchase) return;
                if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    onSelect();
                }
            }}
        >
            <div className="wallet-theater-card-top">
                <span className="wallet-theater-card-title">{product.name}</span>
                {badge ? <span className={cn("wallet-theater-badge", !product.canPurchase && "is-muted")}>{badge}</span> : null}
            </div>

            <div className="wallet-theater-card-metric">
                <span className="wallet-theater-metric-icon" aria-hidden="true">
                    {product.kind === "storage" ? <HardDrive className="size-4" /> : <Sparkles className="size-4" />}
                </span>
                <strong className="wallet-theater-metric-num">{heroValue}</strong>
                <span className="wallet-theater-metric-unit">{heroUnit}</span>
            </div>

            <p className="wallet-theater-card-desc" title={creditUnitHint(product)}>
                {creditUnitHint(product)}
            </p>

            <div className="wallet-theater-card-price">
                <small>{symbol}</small>
                <b>{formatted}</b>
                {selected ? (
                    <span className="wallet-theater-selected-mark">
                        <Check className="size-3.5" aria-hidden="true" />
                        已选
                    </span>
                ) : null}
            </div>

            <button
                type="button"
                className="wallet-theater-card-cta"
                disabled={!product.canPurchase || creating}
                onClick={(event) => {
                    event.stopPropagation();
                    if (!product.canPurchase) return;
                    onSelect();
                    if (canQuickPay) onQuickPay();
                }}
            >
                {!product.canPurchase ? "暂不可购" : creating && selected ? "正在拉起支付…" : canQuickPay ? (product.kind === "storage" ? "立即扩容" : "立即充值") : selected ? "已选套餐" : "选择此套餐"}
            </button>
        </div>
    );
}

function MembershipCard({ product, selected, onSelect }: { product: TopupProduct; selected: boolean; onSelect: () => void }) {
    const { t } = useTranslation();
    return (
        <button type="button" className="wallet-membership-card" data-plan={product.id} aria-pressed={selected} disabled={!product.canPurchase} onClick={onSelect}>
            <span className="wallet-membership-heading">
                <span className="wallet-membership-emblem" aria-hidden="true">
                    <Crown />
                </span>
                <strong>{product.name}</strong>
                <span className="wallet-membership-choice" aria-hidden="true">
                    {selected && <Check />}
                </span>
            </span>
            <span className="wallet-membership-rate">
                <b>{formatPaymentAmount(product.amountFen, product.currency)}</b>
                <span>/ {t("membership.duration", { days: product.membershipDays })}</span>
            </span>
            <span className="wallet-membership-benefits">
                <span>
                    <ShieldCheck aria-hidden="true" />
                    {t("membership.access", { group: product.membershipGroup })}
                </span>
                {product.creditsMicrocredits > 0 && (
                    <span>
                        <Gift aria-hidden="true" />
                        {t("membership.cardBonus", { credits: formatCredits(product.creditsMicrocredits, 6) })}
                    </span>
                )}
            </span>
        </button>
    );
}

function StorageSummary({ usage, grants, onCleanAssets }: { usage?: AccountFileStorageUsage; grants: UserStorageGrant[]; onCleanAssets: () => void }) {
    const { t } = useTranslation();
    const meter = accountStorageMeter(usage);
    const stateMessage = accountStorageStateMessage(meter);
    const activeGrants = grants.filter((grant) => storageGrantActive(grant));
    return (
        <div className="wallet-topup-storage wallet-theater-storage-bar">
            <div className="wallet-topup-storage-usage">
                <span>
                    <Trans i18nKey="account.wallet.topup.used" values={{ used: usage ? meter.usedLabel : "--", total: usage ? meter.totalLabel : "--" }} components={{ b: <b /> }} />
                </span>
                <span
                    className={cn("wallet-topup-storage-track", meter.tone !== "ok" && `is-${meter.tone}`)}
                    role="progressbar"
                    aria-label={t("account.layout.storage.progress")}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(meter.percent)}
                >
                    <span style={{ width: `${meter.percent}%` }} />
                </span>
                <span className="wallet-topup-storage-split">{meter.purchasedLabel ? t("account.wallet.topup.basePurchased", { base: meter.baseLabel, purchased: meter.purchasedLabel }) : t("account.wallet.topup.base", { size: meter.baseLabel })}</span>
            </div>
            {stateMessage ? (
                <div className={cn("wallet-topup-storage-alert", meter.state === "read_only" && "is-read-only")} role="status">
                    <CircleAlert aria-hidden="true" />
                    <span>{stateMessage}</span>
                    <Button size="small" icon={<FolderOpen />} onClick={onCleanAssets}>
                        {t("account.layout.storageNotice.cleanUp")}
                    </Button>
                </div>
            ) : null}
            {activeGrants.length ? (
                <ul className="wallet-topup-grants" aria-label={t("account.wallet.topup.activeGrants")}>
                    {activeGrants.slice(0, 4).map((grant) => (
                        <li key={grant.id} title={grant.productName || (grant.source === "admin" ? t("account.wallet.topup.grantAdmin") : t("account.wallet.topup.grantDefault"))}>
                            +{formatStorageCapacity(grant.bytes)} · {grant.expiresAt ? t("account.wallet.topup.expiresAt", { date: formatStorageDate(grant.expiresAt) }) : t("account.wallet.topup.permanent")}
                        </li>
                    ))}
                    {activeGrants.length > 4 ? <li>{t("account.wallet.topup.moreGrants", { count: activeGrants.length - 4 })}</li> : null}
                </ul>
            ) : null}
        </div>
    );
}

export function WalletTopupPanel({
    loading,
    products,
    paymentOptions,
    usdCnyRate,
    focusKind,
    focusToken,
    selectedProduct,
    onSelectProduct,
    selectedOptionKey,
    onSelectOption,
    creating,
    onPay,
    storageUsage,
    storageGrants,
    membership,
    membershipError,
    onCleanAssets,
}: {
    loading: boolean;
    products: TopupProduct[];
    paymentOptions: PaymentOption[];
    usdCnyRate?: string;
    focusKind?: TopupProductKind;
    focusToken?: number;
    selectedProduct?: TopupProduct;
    onSelectProduct: (id: string) => void;
    selectedOptionKey: string;
    onSelectOption: (key: string) => void;
    creating: boolean;
    onPay: (product?: TopupProduct) => void;
    storageUsage?: AccountFileStorageUsage;
    storageGrants: UserStorageGrant[];
    membership?: MembershipStatus;
    membershipError?: string;
    onCleanAssets: () => void;
}) {
    const { t } = useTranslation();

    const byKind = useMemo<Record<TopupProductKind, TopupProduct[]>>(
        () => ({
            credits: products.filter((item) => item.kind === "credits"),
            storage: products.filter((item) => item.kind === "storage"),
            membership: products.filter((item) => item.kind === "membership").sort((a, b) => (a.membershipDays ?? a.sortOrder) - (b.membershipDays ?? b.sortOrder)),
        }),
        [products],
    );

    const availableKinds = useMemo(
        () => (["membership", "credits", "storage"] as const).filter((kind) => byKind[kind].length > 0 || (kind === "storage" && products.length > 0) || (kind === "membership" && (membership?.periods.length || membershipError))),
        [byKind, membership?.periods.length, membershipError, products.length],
    );

    const [activeKind, setActiveKind] = useState<TopupProductKind>(() => focusKind || (byKind.membership.length > 0 ? "membership" : "credits"));

    useEffect(() => {
        if (focusKind && availableKinds.includes(focusKind)) {
            setActiveKind(focusKind);
        }
    }, [focusKind, focusToken, availableKinds]);

    useEffect(() => {
        if (availableKinds.length > 0 && !availableKinds.includes(activeKind)) {
            setActiveKind(availableKinds[0]!);
        }
    }, [activeKind, availableKinds]);

    if (loading) {
        return (
            <div className="workspace-wallet-content wallet-topup">
                <div className="wallet-theater-stage">
                    <Skeleton active paragraph={{ rows: 7 }} />
                </div>
            </div>
        );
    }

    const activeMeta = KIND_META[activeKind];
    const visibleProducts = byKind[activeKind];
    const selectedKind = selectedProduct ? KIND_META[selectedProduct.kind] : null;
    const SelectedIcon = selectedKind?.icon;
    const selectedOption = paymentOptions.find((option) => option.key === selectedOptionKey);
    const chargeFor = (option: PaymentOption, product = selectedProduct) => (product ? estimatePaymentCharge(product.amountFen, product.currency, option.settlementCurrency, usdCnyRate) : null);
    const selectedCharge = selectedOption ? chargeFor(selectedOption) : null;
    const showConvertedCharge = Boolean(selectedProduct && selectedCharge && selectedCharge.currency !== selectedProduct.currency);
    const selectedOptionPayable = Boolean(selectedOption && (!selectedProduct || selectedCharge));

    const handleSwitchKind = (kind: TopupProductKind) => {
        setActiveKind(kind);
        if (selectedProduct?.kind !== kind) {
            const first = byKind[kind].find((item) => item.canPurchase);
            if (first) onSelectProduct(first.id);
        }
    };

    return (
        <div className="workspace-wallet-content wallet-topup wallet-theater-body">
            <div className="wallet-theater-stage">
                {/* 居中剧场级头部标题 + 极简文字下划线分类切换（零双层胶囊堆叠） */}
                <div className="wallet-theater-hero">
                    <h2>{activeMeta.title}</h2>
                    <p>{activeMeta.subtitle}</p>
                    {availableKinds.length > 1 ? (
                        <div className="wallet-theater-kind-tabs" role="group" aria-label="套餐分类">
                            {availableKinds.map((kind) => {
                                const active = activeKind === kind;
                                return (
                                    <button key={kind} type="button" data-topup-kind-tab={kind} aria-pressed={active} className={cn("wallet-theater-kind-link", active && "is-active")} onClick={() => handleSwitchKind(kind)}>
                                        <span>{KIND_META[kind].title}</span>
                                    </button>
                                );
                            })}
                        </div>
                    ) : null}
                </div>

                {activeKind === "storage" ? <StorageSummary usage={storageUsage} grants={storageGrants} onCleanAssets={onCleanAssets} /> : null}

                {visibleProducts.length ? (
                    activeKind === "membership" ? (
                        <div className="wallet-topup-group is-membership">
                            <div className="wallet-topup-grid">
                                {visibleProducts.map((product) => (
                                    <MembershipCard key={product.id} product={product} selected={selectedProduct?.id === product.id} onSelect={() => onSelectProduct(product.id)} />
                                ))}
                            </div>
                            {membershipError ? <p role="alert">{membershipError}</p> : membership ? <MembershipSchedule state={membership} selected={selectedProduct} /> : null}
                        </div>
                    ) : (
                        <div className="wallet-theater-grid" data-topup-kind={activeKind}>
                            {visibleProducts.map((product, index) => {
                                const payableNow = Boolean(paymentOptions.length > 0 && paymentOptions.some((option) => Boolean(chargeFor(option, product))));
                                return (
                                    <TheaterProductCard
                                        key={product.id}
                                        product={product}
                                        index={index}
                                        total={visibleProducts.length}
                                        selected={selectedProduct?.id === product.id}
                                        canQuickPay={payableNow}
                                        creating={creating}
                                        onSelect={() => onSelectProduct(product.id)}
                                        onQuickPay={() => onPay(product)}
                                    />
                                );
                            })}
                        </div>
                    )
                ) : (
                    <div className="wallet-topup-group-empty">{t(`${activeMeta.key}.empty`)}</div>
                )}

                <p className="wallet-theater-disclaimer">提示：充值实时到账，积分不可转让或提现；订单记录与支付凭证可随时在顶部「我的订单」查验。</p>
            </div>

            {products.length ? (
                <footer className="wallet-topup-checkout wallet-theater-checkout">
                    <div className="wallet-theater-checkout-inner">
                        <div className={cn("wallet-topup-checkout-summary", selectedProduct && `is-${selectedProduct.kind}`)}>
                            {selectedProduct && SelectedIcon ? (
                                <>
                                    <span className="wallet-topup-kind-icon" aria-hidden="true">
                                        <SelectedIcon />
                                    </span>
                                    <span>
                                        <strong>{selectedProduct.name}</strong>
                                        <small>
                                            {topupProductValue(selectedProduct)}
                                            {selectedProduct.kind === "storage" ? ` · ${formatStorageDuration(selectedProduct.storageDurationDays)}` : ""}
                                        </small>
                                    </span>
                                    <b className="wallet-topup-checkout-price">
                                        {formatPaymentAmount(selectedProduct.amountFen, selectedProduct.currency)}
                                        {showConvertedCharge && selectedCharge ? (
                                            <small title={t("account.wallet.topup.convertedTitle", { rate: usdCnyRate })}>
                                                {t("account.wallet.topup.convertedAmount", { amount: formatPaymentAmount(selectedCharge.amountFen, selectedCharge.currency) })}
                                            </small>
                                        ) : null}
                                    </b>
                                </>
                            ) : (
                                <span className="wallet-topup-checkout-hint">{t("account.wallet.topup.selectPlan")}</span>
                            )}
                        </div>
                        <div className="wallet-theater-checkout-right">
                            {paymentOptions.length ? (
                                <div className="workspace-wallet-providers wallet-theater-providers" role="radiogroup" aria-label={t("account.wallet.topup.paymentMethod")}>
                                    {paymentOptions.map((option) => {
                                        const unavailable = Boolean(selectedProduct && !chargeFor(option));
                                        return (
                                            <button
                                                key={option.key}
                                                type="button"
                                                role="radio"
                                                aria-label={option.name}
                                                aria-checked={selectedOptionKey === option.key}
                                                className={selectedOptionKey === option.key ? "is-selected" : ""}
                                                disabled={unavailable}
                                                title={unavailable ? t("account.wallet.topup.currencyUnsupported", { settlement: option.settlementCurrency, currency: selectedProduct?.currency }) : option.name}
                                                onClick={() => onSelectOption(option.key)}
                                            >
                                                <PaymentBrandIcon providerId={option.providerId} icon={option.icon} compact />
                                                <span className="wallet-theater-provider-name">{paymentOptionBrandLabel(option)}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : (
                                <span className="wallet-topup-checkout-hint">{t("account.wallet.topup.noProvider")}</span>
                            )}
                            <button
                                type="button"
                                className={cn("wallet-theater-submit-btn", selectedProduct?.kind === "storage" && "is-storage")}
                                disabled={creating || !selectedProduct || !selectedProduct.canPurchase || !selectedOptionPayable || (selectedProduct.kind === "membership" && (!membership?.salesEnabled || !!membershipError))}
                                onClick={() => onPay()}
                            >
                                {creating ? "正在拉起支付…" : t("account.wallet.topup.payNow")}
                            </button>
                        </div>
                    </div>
                </footer>
            ) : (
                <div className="workspace-wallet-inline-state">
                    <CircleAlert />
                    <div>
                        <strong>{t("account.wallet.topup.unavailableTitle")}</strong>
                        <span>{t("account.wallet.topup.unavailableDescription")}</span>
                    </div>
                </div>
            )}
        </div>
    );
}
