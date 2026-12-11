import { useCallback, useEffect, useRef, useState } from "react";
import { Download, Link, Trash2, Upload } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, Badge } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { http } from "@/lib/api";
import { formatBytes, formatTime } from "@/lib/utils";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

type AssetItem = {
  id: string;
  name: string;
  kind: string;
  mimeType: string;
  sizeBytes: number;
  publicUrl: string;
  createdAt: string;
};

export function AssetsPage() {
  const limits = useGlobalConfigStore((s) => s.config.limits);
  const pageSize = useGlobalConfigStore((s) => s.config.defaults.pagination.assets);

  const [assets, setAssets] = useState<AssetItem[]>([]);
  const [usedBytes, setUsedBytes] = useState(0);
  const [remoteUrl, setRemoteUrl] = useState("");
  const [uploading, setUploading] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const refresh = useCallback(async () => {
    try {
      const data = await http.get<{ assets: AssetItem[]; usedBytes: number }>(`/api/v1/assets?pageSize=${pageSize}`);
      setAssets(data.assets || []);
      setUsedBytes(data.usedBytes || 0);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "加载资产失败");
    }
  }, [pageSize]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const handleUpload = async (file: File) => {
    const maxBytes = limits.resourceUploadMB * 1024 * 1024;
    if (file.size > maxBytes) {
      toast.error(`文件超过全局配置的单文件上限（${limits.resourceUploadMB} MB）`);
      return;
    }
    setUploading(true);
    try {
      const form = new FormData();
      form.append("file", file);
      await http.post("/api/v1/assets/upload", form);
      toast.success("上传成功");
      await refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "上传失败");
    } finally {
      setUploading(false);
    }
  };

  const handleImportUrl = async () => {
    if (!remoteUrl.trim()) return;
    setUploading(true);
    try {
      await http.post("/api/v1/assets/import-url", { url: remoteUrl.trim() });
      setRemoteUrl("");
      toast.success("远程媒体已安全导入");
      await refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "导入失败");
    } finally {
      setUploading(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await http.delete(`/api/v1/assets/${id}`);
      toast.success("已删除资产");
      await refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "删除失败");
    }
  };

  return (
    <div className="p-6 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">个人资产库</h1>
          <p className="text-sm text-muted-foreground">
            已用 {formatBytes(usedBytes)} / 上限 {limits.storedFileGB} GB（单文件上限 {limits.resourceUploadMB} MB，由全局配置中心统一下发）
          </p>
        </div>
        <div className="flex items-center gap-2">
          <input
            ref={fileRef}
            type="file"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) void handleUpload(f);
              e.target.value = "";
            }}
          />
          <Button onClick={() => fileRef.current?.click()} disabled={uploading}>
            <Upload className="h-4 w-4" />
            上传文件
          </Button>
        </div>
      </div>

      <div className="flex max-w-xl items-center gap-2">
        <Input value={remoteUrl} onChange={(e) => setRemoteUrl(e.target.value)} placeholder="粘贴公网图片/视频/音频 URL 安全导入（内置 SSRF 拦截）" />
        <Button variant="outline" onClick={handleImportUrl} disabled={uploading}>
          <Link className="h-4 w-4" />
          导入 URL
        </Button>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {assets.map((a) => (
          <Card key={a.id} className="overflow-hidden">
            <div className="flex h-40 items-center justify-center bg-muted">
              {a.kind === "image" ? (
                <img src={a.publicUrl} alt={a.name} className="h-full w-full object-cover" />
              ) : (
                <Badge variant="outline">{a.kind.toUpperCase()}</Badge>
              )}
            </div>
            <CardContent className="p-3 space-y-2">
              <div className="truncate text-sm font-medium" title={a.name}>
                {a.name}
              </div>
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>{formatBytes(a.sizeBytes)}</span>
                <span>{formatTime(a.createdAt)}</span>
              </div>
              <div className="flex items-center gap-1.5 pt-1">
                <Button size="sm" variant="outline" className="flex-1" asChild>
                  <a href={a.publicUrl} target="_blank" rel="noreferrer">
                    <Download className="h-3.5 w-3.5" />
                    查看
                  </a>
                </Button>
                <Button size="icon" variant="ghost" className="h-8 w-8 text-destructive" onClick={() => void handleDelete(a.id)}>
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
        {assets.length === 0 && (
          <div className="col-span-full rounded-xl border border-dashed border-border p-12 text-center text-sm text-muted-foreground">
            还没有上传过任何资产，点击右上角「上传文件」开始。
          </div>
        )}
      </div>
    </div>
  );
}
