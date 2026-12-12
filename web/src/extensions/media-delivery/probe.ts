export type MediaProbeInput = {
    probeUrl: string;
    latencyThresholdMs: number;
    probeTimeoutMs: number;
};

export type MediaProbeResult = {
    elapsedMs: number;
    route: "r2" | "server";
    failure?: "timeout" | "network" | "http";
    status?: number;
};

// Manual diagnostics and automatic selection use the same uncached browser request.
export async function measureMediaLatency(input: MediaProbeInput, fetcher: typeof fetch = fetch, now = () => performance.now(), signal?: AbortSignal): Promise<MediaProbeResult> {
    const controller = new AbortController();
    const cancel = () => controller.abort();
    signal?.addEventListener("abort", cancel, { once: true });
    if (signal?.aborted) controller.abort();
    let timedOut = false;
    const timer = setTimeout(() => {
        timedOut = true;
        controller.abort();
    }, input.probeTimeoutMs);
    const start = now();
    try {
        const url = new URL(input.probeUrl);
        url.searchParams.set("probe", `${Date.now()}-${Math.random().toString(36).slice(2)}`);
        const response = await fetcher(url.toString(), { method: "HEAD", mode: "cors", credentials: "omit", cache: "no-store", signal: controller.signal });
        const elapsedMs = Math.max(0, now() - start);
        if (signal?.aborted) throw new DOMException("探测已取消", "AbortError");
        return { elapsedMs, route: response.ok && !timedOut && elapsedMs <= input.latencyThresholdMs ? "r2" : "server", status: response.status, failure: timedOut ? "timeout" : response.ok ? undefined : "http" };
    } catch {
        if (signal?.aborted) throw new DOMException("探测已取消", "AbortError");
        return { elapsedMs: Math.max(0, now() - start), route: "server", failure: timedOut ? "timeout" : "network" };
    } finally {
        clearTimeout(timer);
        signal?.removeEventListener("abort", cancel);
    }
}
