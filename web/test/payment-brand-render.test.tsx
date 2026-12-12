import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { WalletTopupPanel } from "@/components/layout/workspace-wallet-topup";
import type { PaymentProvider, TopupProduct } from "@/services/api/payments";
import { paymentOptionsFromProviders } from "@/lib/payment-options";

test("main wallet payment selector renders Alipay brand for the native plugin", () => {
    const product = { id: "credits", name: "10 credits", kind: "credits", canPurchase: true, creditsMicrocredits: 10_000_000, amountFen: 1000, currency: "CNY" } as TopupProduct;
    const provider = { id: "huabu-huifu-alipay-overseas", name: "支付宝（汇付海外）", icon: "brand:alipay", enabled: true, configured: true } as PaymentProvider;
    const noop = () => {};
    const html = renderToStaticMarkup(
        <WalletTopupPanel
            loading={false}
            products={[product]}
            paymentOptions={paymentOptionsFromProviders([provider])}
            selectedProduct={product}
            selectedOptionKey={provider.id}
            onSelectProduct={noop}
            onSelectOption={noop}
            creating={false}
            onPay={noop}
            storageGrants={[]}
            onCleanAssets={noop}
        />,
    );
    expect(html).toContain('data-icon="alipay-circle"');
    expect(html).toContain("支付宝");
    const button = html.match(/<button[^>]*role="radio"[^>]*>([\s\S]*?)<\/button>/)?.[1];
    expect(button).toBeDefined();
    expect(button).not.toContain(provider.name);
    expect(html).toContain(`aria-label="${provider.name}"`);
});
