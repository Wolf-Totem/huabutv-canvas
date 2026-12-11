import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { SchemaPageRenderer, type SDUIPageSpec } from "@/components/sdui/schema-page-renderer";
import { SandboxExtensionHost } from "@/components/sandbox/sandbox-host";
import { http } from "@/lib/api";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

export function ExtensionPage() {
  const { extId = "", "*": rest = "home" } = useParams();
  const pageKey = rest || "home";
  const allNavs = useGlobalConfigStore((s) => [...s.config.extensions.workspaceNav, ...s.config.extensions.adminNav]);
  const navEntry = allNavs.find((n) => n.extId === extId && (n.schemaPath === pageKey || n.path.endsWith(`/${pageKey}`)));

  const [spec, setSpec] = useState<SDUIPageSpec | null>(null);
  const [error, setError] = useState<string>("");

  useEffect(() => {
    if (navEntry?.renderMode === "sandbox") return;
    setError("");
    setSpec(null);
    void http
      .get<SDUIPageSpec>(`/api/v1/ext/${extId}/sdui/${pageKey}`)
      .then((res) => setSpec(res))
      .catch((err) => setError(err instanceof Error ? err.message : "加载扩展页面失败"));
  }, [extId, pageKey, navEntry?.renderMode]);

  if (navEntry?.renderMode === "sandbox" && navEntry.sandboxUrl) {
    return (
      <div className="p-4">
        <SandboxExtensionHost extId={extId} src={navEntry.sandboxUrl} title={navEntry.title} />
      </div>
    );
  }

  return (
    <div className="p-6">
      {error && <div className="rounded-lg border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">{error}</div>}
      {!error && !spec && <div className="text-sm text-muted-foreground">正在从底座扩展总线加载页面...</div>}
      {spec && <SchemaPageRenderer extId={extId} spec={spec} />}
    </div>
  );
}
