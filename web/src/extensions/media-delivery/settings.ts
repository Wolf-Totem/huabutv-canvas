export type MediaDeliverySettings = {
    enabled: boolean;
    networkProbeEnabled: boolean;
    manualRoute: "r2" | "server";
    latencyThresholdMs: number;
    probeTimeoutMs: number;
    routeDecisionTtlSeconds: number;
};
export const defaultMediaDelivery: MediaDeliverySettings = { enabled: false, networkProbeEnabled: true, manualRoute: "r2", latencyThresholdMs: 800, probeTimeoutMs: 2500, routeDecisionTtlSeconds: 14400 };
