import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { probeRoute, relayURLNeedsRefresh, type MediaDeliveryPolicy } from "../src/extensions/media-delivery/route";
import { defaultMediaDelivery } from "../src/extensions/media-delivery/settings";

const policy: MediaDeliveryPolicy = { ...defaultMediaDelivery, enabled: true, probeUrl: "https://huabutv.gway.dev/probe.bin", publicBaseUrl: "https://huabutv.gway.dev", revision: "1" };
describe("media route selection", () => {
    test("fast R2 stays direct; slow R2 selects server", async () => {
        const fetcher = (async () => new Response(null, { status: 200 })) as typeof fetch;
        let time = 0;
        expect(
            await probeRoute(policy, fetcher, () => {
                time += 100;
                return time;
            }),
        ).toBe("r2");
        time = 0;
        expect(
            await probeRoute(policy, fetcher, () => {
                time += 900;
                return time;
            }),
        ).toBe("server");
    });
    test("failure selects server; manual mode never probes", async () => {
        let calls = 0;
        const fetcher = (async () => {
            calls++;
            throw new TypeError("network error");
        }) as unknown as typeof fetch;
        expect(await probeRoute(policy, fetcher)).toBe("server");
        expect(await probeRoute({ ...policy, networkProbeEnabled: false, manualRoute: "r2" }, fetcher)).toBe("r2");
        expect(calls).toBe(1);
    });
    test("configuration has no browser media cache controls", () => {
        expect(Object.keys(defaultMediaDelivery).some((key) => key.includes("MediaCache"))).toBe(false);
        const controls = readFileSync(new URL("../src/extensions/media-delivery/storage-controls.tsx", import.meta.url), "utf8");
        expect(controls).not.toContain("browserMediaCache");
    });
    test("expired relay signatures refresh without changing address or Blob caches", () => {
        const now = 1_800_000_000_000;
        expect(relayURLNeedsRefresh(undefined, now)).toBe(true);
        expect(relayURLNeedsRefresh("/api/public/resources/a/relay?expires=not-a-number", now)).toBe(true);
        expect(relayURLNeedsRefresh(`/api/public/resources/a/relay?expires=${now / 1000 - 1}`, now)).toBe(true);
        expect(relayURLNeedsRefresh(`/api/public/resources/a/relay?expires=${now / 1000 + 3600}`, now)).toBe(false);
    });
});
