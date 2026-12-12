import { useEffect, useRef, useState } from "react";
import { Button, Form } from "antd";
import { Radar } from "lucide-react";
import { http } from "@/services/api/request";
import type { MediaDeliveryPolicy } from "./route";
import type { MediaDeliverySettings } from "./settings";
import { measureMediaLatency } from "./probe";

export function MediaProbeButton() {
    const form = Form.useFormInstance<{ mediaDelivery: MediaDeliverySettings }>();
    const [busy, setBusy] = useState(false);
    const [result, setResult] = useState("");
    const [error, setError] = useState(false);
    const pending = useRef<AbortController | null>(null);
    useEffect(() => () => pending.current?.abort(), []);
    const probe = async () => {
        if (pending.current) return;
        const controller = new AbortController();
        pending.current = controller;
        setBusy(true);
        setResult("");
        setError(false);
        try {
            await form.validateFields([
                ["mediaDelivery", "latencyThresholdMs"],
                ["mediaDelivery", "probeTimeoutMs"],
            ]);
            const draft = form.getFieldValue("mediaDelivery") as MediaDeliverySettings;
            if (draft.probeTimeoutMs <= draft.latencyThresholdMs) throw new Error("探测超时必须大于延迟阈值");
            const policy = await http.get<MediaDeliveryPolicy>("/resources/delivery-policy", { signal: controller.signal, timeout: 5000 });
            if (controller.signal.aborted) return;
            if (!policy.publicBaseUrl) throw new Error("请先将 R2 启用为默认存储，再探测其访问延迟");
            const measured = await measureMediaLatency({ ...policy, latencyThresholdMs: draft.latencyThresholdMs, probeTimeoutMs: draft.probeTimeoutMs }, fetch, () => performance.now(), controller.signal);
            const time = Math.round(measured.elapsedMs);
            if (measured.failure) {
                const reason = measured.failure === "timeout" ? `超过 ${draft.probeTimeoutMs} ms 仍未响应` : measured.failure === "http" ? `HTTP ${measured.status}` : "网络或跨域访问失败";
                setResult(`R2 探测失败：${reason}；建议使用服务器临时中转。`);
                setError(true);
            } else {
                setResult(`当前浏览器 → R2：${time} ms；阈值 ${draft.latencyThresholdMs} ms；建议${measured.route === "r2" ? "直连 R2" : "使用服务器临时中转"}。`);
            }
        } catch (cause: unknown) {
            if (controller.signal.aborted) return;
            setResult(cause instanceof Error ? cause.message : "请先填写有效的延迟阈值与超时参数");
            setError(true);
        } finally {
            if (pending.current === controller) pending.current = null;
            if (!controller.signal.aborted) setBusy(false);
        }
    };
    return (
        <div className="mt-3">
            <Button icon={<Radar className="size-4" />} loading={busy} onClick={() => void probe()}>
                探测当前网络延迟
            </Button>
            <p className="mt-2 text-sm text-foreground/55">探测当前浏览器到已启用 R2 的访问延迟，使用本页阈值和超时草稿；仅显示结果，不保存设置或更改已记忆线路。</p>
            {result ? (
                <p role={error ? "alert" : "status"} aria-live="polite" className="mt-2 text-sm">
                    {result}
                </p>
            ) : null}
        </div>
    );
}
