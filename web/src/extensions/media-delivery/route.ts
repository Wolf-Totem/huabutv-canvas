import { getActiveUserScope } from "@/lib/user-scope";
import { http } from "@/services/api/request";
import type { ResourceAccess, ResourceAccessPurpose } from "@/services/api/resources";
import { measureMediaLatency } from "./probe";

export type MediaDeliveryPolicy = {
    enabled: boolean;
    networkProbeEnabled: boolean;
    manualRoute: "r2" | "server";
    latencyThresholdMs: number;
    probeTimeoutMs: number;
    routeDecisionTtlSeconds: number;
    probeUrl: string;
    publicBaseUrl: string;
    revision: string;
};
export const defaultMediaDelivery = { enabled: false, networkProbeEnabled: true, manualRoute: "r2" as const, latencyThresholdMs: 800, probeTimeoutMs: 2500, routeDecisionTtlSeconds: 14400 };
export function relayURLNeedsRefresh(value: string | undefined, now = Date.now()) {
    if (!value) return true;
    try {
        const expires = Number(new URL(value, "https://media.invalid").searchParams.get("expires"));
        return !Number.isFinite(expires) || expires * 1000 <= now + 30_000;
    } catch {
        return true;
    }
}
type Decision = { route: "r2" | "server"; revision: string; expiresAt: number };
const policies = new Map<string, { until: number; value: Promise<MediaDeliveryPolicy> }>();
const decisions = new Map<string, Promise<Decision>>();
let networkEpoch = 0;

function assertScope(scope: string, epoch: number) {
    if (scope !== getActiveUserScope() || epoch !== networkEpoch) throw new DOMException("媒体线路请求已失效", "AbortError");
}

function policy(scope: string) {
    const old = policies.get(scope);
    if (old && old.until > Date.now()) return old.value;
    const value = http.get<MediaDeliveryPolicy>("/resources/delivery-policy", { timeout: 5000 });
    policies.set(scope, { until: Date.now() + 30_000, value });
    void value.catch(() => {
        if (policies.get(scope)?.value === value) policies.delete(scope);
    });
    return value;
}

export async function probeRoute(p: MediaDeliveryPolicy, fetcher: typeof fetch = fetch, now = () => performance.now()): Promise<"r2" | "server"> {
    if (!p.networkProbeEnabled) return p.manualRoute;
    return (await measureMediaLatency(p, fetcher, now)).route;
}

async function decision(p: MediaDeliveryPolicy, scope: string, epoch: number) {
    const key = `media-route-v1:${location.host}:${scope}`;
    try {
        const saved = JSON.parse(sessionStorage.getItem(key) || "null") as Decision | null;
        if (saved && saved.revision === p.revision && saved.expiresAt > Date.now() && ["r2", "server"].includes(saved.route)) return saved;
    } catch {
        /* Session route memory is optional; existing media caches are untouched. */
    }
    const pendingKey = `${key}:${p.revision}:${epoch}`;
    const old = decisions.get(pendingKey);
    if (old) return old;
    const pending = (async () => {
        const route = await probeRoute(p);
        assertScope(scope, epoch);
        const result: Decision = { route, revision: p.revision, expiresAt: Date.now() + p.routeDecisionTtlSeconds * 1000 };
        try {
            sessionStorage.setItem(key, JSON.stringify(result));
        } catch {
            /* Storage may be disabled. */
        }
        return result;
    })().finally(() => decisions.delete(pendingKey));
    decisions.set(pendingKey, pending);
    return pending;
}

// This adapter runs after the existing address cache. It never reads/writes Blob caches.
export async function routeResourceAccess(access: ResourceAccess, purpose: ResourceAccessPurpose) {
    if (!["display", "browser-process"].includes(purpose)) return access;
    const scope = getActiveUserScope();
    if (scope === "guest") return access;
    const epoch = networkEpoch;
    let p: MediaDeliveryPolicy;
    try {
        p = await policy(scope);
    } catch {
        assertScope(scope, epoch);
        return access;
    }
    assertScope(scope, epoch);
    let current = access;
    const staleOrigin = Boolean(p.publicBaseUrl && /^https?:/.test(access.url) && !access.url.startsWith(`${p.publicBaseUrl}/`));
    // Old persisted addresses remain intact; refresh their delivery at the network boundary.
    if (staleOrigin || (p.enabled && relayURLNeedsRefresh(access.relayUrl))) {
        const result = await http.post<{ items: Array<{ access?: ResourceAccess; error?: { msg?: string } }> }>("/resources/access", [{ resourceId: access.resourceId, purpose, variant: access.requestedVariant }], { timeout: 15_000 });
        assertScope(scope, epoch);
        if (!result.items[0]?.access) throw new Error(result.items[0]?.error?.msg || "媒体访问授权失败");
        current = result.items[0].access;
    }
    if (!p.enabled || !current.relayUrl) return current;
    const selected = await decision(p, scope, epoch);
    assertScope(scope, epoch);
    return selected.route === "server" ? { ...current, delivery: "platform-proxy" as const, url: current.relayUrl } : current;
}

if (typeof window !== "undefined") {
    const reset = () => {
        networkEpoch += 1;
        policies.clear();
        decisions.clear();
        try {
            for (const key of Object.keys(sessionStorage)) if (key.startsWith("media-route-v1:")) sessionStorage.removeItem(key);
        } catch {
            /* Optional route memory. */
        }
    };
    window.addEventListener("online", reset);
    window.addEventListener("offline", reset);
    (navigator as Navigator & { connection?: EventTarget }).connection?.addEventListener("change", reset);
}
