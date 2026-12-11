import { useEffect, useRef } from "react";
import { toast } from "sonner";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

export function SandboxExtensionHost({ extId, src, title }: { extId: string; src: string; title: string }) {
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const theme = useGlobalConfigStore((s) => s.theme);
  const primaryColor = useGlobalConfigStore((s) => s.config.appearance.primaryColor);

  useEffect(() => {
    const win = iframeRef.current?.contentWindow;
    if (!win) return;
    win.postMessage({ type: "huabutv:theme", theme, primaryColor, extId }, "*");
  }, [theme, primaryColor, extId]);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      if (event.source !== iframeRef.current?.contentWindow) return;
      const msg = event.data as { type?: string; level?: string; text?: string } | null;
      if (msg?.type === "huabutv:toast" && msg.text) {
        if (msg.level === "error") toast.error(msg.text);
        else toast.success(msg.text);
      }
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, []);

  return (
    <div className="h-[calc(100vh-7rem)] w-full overflow-hidden rounded-xl border border-border bg-card">
      <iframe
        ref={iframeRef}
        title={title}
        src={src}
        sandbox="allow-scripts allow-forms"
        className="h-full w-full border-0"
      />
    </div>
  );
}
