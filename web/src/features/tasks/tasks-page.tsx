import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, Badge } from "@/components/ui/card";
import { http } from "@/lib/api";
import { formatTime } from "@/lib/utils";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

type TaskRow = {
  id: string;
  capability: string;
  modelKey: string;
  status: string;
  progress: number;
  prompt: string;
  errorMsg?: string;
  createdAt: string;
};

export function TasksPage() {
  const pageSize = useGlobalConfigStore((s) => s.config.defaults.pagination.default);
  const [tasks, setTasks] = useState<TaskRow[]>([]);

  const load = async () => {
    try {
      const res = await http.get<{ tasks: TaskRow[] }>(`/api/v1/tasks?pageSize=${pageSize}`);
      setTasks(res.tasks || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "加载任务失败");
    }
  };

  useEffect(() => {
    void load();
  }, [pageSize]);

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">任务中心</h1>
          <p className="text-sm text-muted-foreground">所有 AI 任务均带幂等防重保护，失败自动退还预扣积分</p>
        </div>
        <Button variant="outline" size="sm" onClick={() => void load()}>
          <RefreshCw className="h-4 w-4" />
          刷新
        </Button>
      </div>

      <Card>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="border-b border-border bg-muted/50 text-left">
              <tr>
                <th className="px-4 py-3 font-medium text-muted-foreground">任务 ID</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">能力 / 模型</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">提示词</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">状态</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">创建时间</th>
              </tr>
            </thead>
            <tbody>
              {tasks.map((t) => (
                <tr key={t.id} className="border-b border-border last:border-0">
                  <td className="px-4 py-3 font-mono text-xs">{t.id}</td>
                  <td className="px-4 py-3">
                    <Badge variant="outline" className="mr-1.5">
                      {t.capability}
                    </Badge>
                    <span>{t.modelKey}</span>
                  </td>
                  <td className="max-w-xs truncate px-4 py-3 text-muted-foreground">{t.prompt}</td>
                  <td className="px-4 py-3">
                    <Badge variant={t.status === "succeeded" ? "success" : t.status === "failed" ? "destructive" : "secondary"}>
                      {t.status} ({t.progress}%)
                    </Badge>
                    {t.errorMsg && <div className="mt-1 text-xs text-destructive">{t.errorMsg}</div>}
                  </td>
                  <td className="px-4 py-3 text-xs text-muted-foreground">{formatTime(t.createdAt)}</td>
                </tr>
              ))}
              {tasks.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-muted-foreground">
                    暂无生成任务记录
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  );
}
