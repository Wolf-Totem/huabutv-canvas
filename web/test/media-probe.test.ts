import { expect, test } from "bun:test";
import { measureMediaLatency } from "../src/extensions/media-delivery/probe";

const input = { probeUrl: "https://media.example/probe.bin", latencyThresholdMs: 800, probeTimeoutMs: 2500 };

test("diagnostics use uncached credential-free HEAD and report exact threshold selection", async () => {
    const fetcher = (async (url: string, init: RequestInit) => {
        expect(new URL(url).searchParams.has("probe")).toBe(true);
        expect(init).toMatchObject({ method: "HEAD", mode: "cors", credentials: "omit", cache: "no-store" });
        return new Response(null, { status: 200 });
    }) as typeof fetch;
    let time = 0;
    const fast = await measureMediaLatency(input, fetcher, () => {
        time += 800;
        return time;
    });
    expect(fast).toMatchObject({ route: "r2", elapsedMs: 800, status: 200 });
    time = 0;
    expect(
        await measureMediaLatency(input, fetcher, () => {
            time += 801;
            return time;
        }),
    ).toMatchObject({ route: "server", elapsedMs: 801 });
});

test("HTTP and CORS failures recommend server without reporting a successful latency", async () => {
    expect(await measureMediaLatency(input, (async () => new Response(null, { status: 403 })) as typeof fetch)).toMatchObject({ route: "server", failure: "http", status: 403 });
    expect(
        await measureMediaLatency(input, (async () => {
            throw new TypeError("CORS");
        }) as typeof fetch),
    ).toMatchObject({ route: "server", failure: "network" });
});

test("request timeout and caller cancellation remain distinguishable", async () => {
    const fetcher = ((_url: string, init: RequestInit) =>
        new Promise<Response>((_resolve, reject) => {
            init.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")), { once: true });
        })) as typeof fetch;
    expect(await measureMediaLatency({ ...input, probeTimeoutMs: 5 }, fetcher)).toMatchObject({ failure: "timeout", route: "server" });
    const controller = new AbortController();
    const pending = measureMediaLatency(input, fetcher, () => performance.now(), controller.signal);
    controller.abort();
    await expect(pending).rejects.toMatchObject({ name: "AbortError" });
});
