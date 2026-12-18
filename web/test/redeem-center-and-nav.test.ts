import { expect, test } from "bun:test";
import { extractRedeemCode, formatRedeemSuccessMessage } from "../src/lib/redeem-code";
import { normalizeRedeemKind, redeemKindLabel } from "../src/services/api/wallet";

test("extractRedeemCode extracts 32-char hex redeem codes from plain and noisy clipboard text", () => {
    const sample = "0123456789abcdef0123456789abcdef";
    expect(extractRedeemCode(sample)).toBe(sample);
    expect(extractRedeemCode(sample.toUpperCase())).toBe(sample);
    expect(extractRedeemCode(`订单已完成，您的卡密：${sample.toUpperCase()}（请妥善保存）`)).toBe(sample);
    expect(extractRedeemCode("0123-4567-89ab-cdef-0123-4567-89ab-cdef")).toBe(sample);
    expect(extractRedeemCode("太短了12345")).toBe("");
    expect(extractRedeemCode("")).toBe("");
});

test("formatRedeemSuccessMessage formats credits, storage, and membership rewards clearly", () => {
    expect(formatRedeemSuccessMessage({ kind: "credits", amountMicrocredits: 50_000_000 })).toContain("50 积分");
    expect(formatRedeemSuccessMessage({ kind: "credits", amountMicrocredits: 20_000_000, allowedCapability: "video" })).toContain("仅限视频");
    expect(formatRedeemSuccessMessage({ kind: "storage", storageBytes: 100 * 1024 ** 3, storageDurationDays: 30 })).toContain("100 GB");
    expect(formatRedeemSuccessMessage({ kind: "storage", storageBytes: 1024 ** 4, storageDurationDays: 0 })).toContain("永久有效");
    expect(
        formatRedeemSuccessMessage({
            kind: "membership",
            membershipGroup: "vip",
            membershipGroupName: "尊享 VIP",
            membershipDays: 30,
            amountMicrocredits: 100_000_000,
        }),
    ).toBe("兑换成功！已开通「尊享 VIP」30 天，另赠 100 积分");
    expect(normalizeRedeemKind("storage")).toBe("storage");
    expect(normalizeRedeemKind("membership")).toBe("membership");
    expect(normalizeRedeemKind("")).toBe("credits");
    expect(redeemKindLabel("storage")).toBe("云端容量");
    expect(redeemKindLabel("membership")).toBe("会员卡");
});

test("collapsed sidebar rail pins short drama (projects) directly in primary group", async () => {
    const source = await Bun.file(new URL("../src/components/layout/workspace-sidebar-nav.tsx", import.meta.url)).text();
    const firstGroupEnd = source.indexOf('heading: t("nav.sidebar.headingTools")');
    expect(firstGroupEnd).toBeGreaterThan(0);
    const primaryGroup = source.slice(0, firstGroupEnd);
    const toolsGroup = source.slice(firstGroupEnd);
    expect(primaryGroup).toContain('toolItem("projects", "/projects", t)');
    expect(primaryGroup).toContain('collapsedTitle: "短剧"');
    expect(toolsGroup).not.toContain('toolItem("projects", "/projects", t)');
});

test("wallet host and modal honor dual independent onlinePaymentEnabled and redeemShopEnabled toggles", async () => {
    const [hostSource, modalSource, shopSource, topbarSource, featureAdminSource, redeemAdminSource] = await Promise.all([
        Bun.file(new URL("../src/components/layout/workspace-wallet-host.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/components/layout/workspace-wallet-modal.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/components/layout/workspace-redeem-shop.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/components/layout/workspace-top-bar.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/admin/components/feature-availability-panel.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/admin/components/redemption-codes-panel.tsx", import.meta.url)).text(),
    ]);
    expect(hostSource).toContain("onlinePaymentEnabled={onlinePaymentEnabled}");
    expect(hostSource).toContain("redeemShopEnabled={redeemShopEnabled}");
    expect(hostSource).toContain("initialRedeemCode={openDetail.redeemCode}");
    expect(hostSource).toContain('params.get("redeem")');
    expect(modalSource).toContain("{onlinePaymentEnabled ? (");
    expect(modalSource).toContain("{redeemShopEnabled ? (");
    expect(modalSource).toContain('open={open && activeTab === "redeem"}');
    expect(modalSource).toContain("WorkspaceRedeemShop");
    expect(modalSource).not.toContain('activeTab === "shop"');
    expect(modalSource).toContain("一键粘贴并兑换");
    expect(modalSource).toContain("onPaste={handleRedeemPaste}");
    expect(modalSource).not.toContain("<iframe");
    expect(shopSource).toContain("getRedeemShopCatalog");
    expect(shopSource).toContain("createRedeemShopOrder");
    expect(shopSource).toContain("queryRedeemShopOrder");
    expect(shopSource).toContain("立即支付并自动兑换");
    expect(shopSource).toContain("PaymentCheckoutCode");
    expect(shopSource).not.toContain("<iframe");
    expect(topbarSource).toContain('onlinePaymentEnabled || redeemShopEnabled ? t("account.wallet.tabTopup") : t("account.wallet.tabRedeem")');
    expect(topbarSource).not.toContain('"发卡购买"');
    expect(featureAdminSource).toContain('"onlinePaymentEnabled"');
    expect(featureAdminSource).toContain('"redeemShopEnabled"');
    expect(redeemAdminSource).toContain("redeemShopEnabled");
});
