import { describe, expect, it, vi } from "vitest";
import { formatBytes, formatCredits } from "../src/lib/utils";
import { useGlobalConfigStore } from "../src/stores/use-global-config-store";

describe("huabutv-canvas global config & utils", () => {
  it("formats credits using global dynamic creditScale", () => {
    expect(formatCredits(10_000_000, 1_000_000)).toBe("10");
    expect(formatCredits(500_000, 1_000_000)).toBe("0.5");
    expect(formatCredits(250, 100)).toBe("2.5");
    expect(formatBytes(1536)).toBe("1.5 KB");
  });

  it("bootstraps global config once and handles ETag 304 without dropping state", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: 0,
            msg: "ok",
            data: {
              ...useGlobalConfigStore.getState().config,
              revision: "v2-abc",
              appearance: {
                ...useGlobalConfigStore.getState().config.appearance,
                brandName: "花布轻底座",
                brandSlug: "huabutv-lite",
              },
              outboundUserAgent: "huabutv-lite/1.0 (+https://app.huabutv.com)",
            },
          }),
          { status: 200, headers: { ETag: '"v2-abc"' } },
        ),
      )
      .mockResolvedValueOnce(new Response(null, { status: 304 }));

    vi.stubGlobal("fetch", fetchMock);
    const first = await useGlobalConfigStore.getState().bootstrap(true);
    expect(first.appearance.brandName).toBe("花布轻底座");
    expect(useGlobalConfigStore.getState().etag).toBe('"v2-abc"');

    const second = await useGlobalConfigStore.getState().bootstrap(false);
    expect(second.appearance.brandName).toBe("花布轻底座");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    vi.unstubAllGlobals();
  });
});
