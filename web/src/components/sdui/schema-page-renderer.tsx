import { useState } from "react";
import { Copy, Play } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle, Badge } from "@/components/ui/card";
import { Input, Label, Textarea } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Switch } from "@/components/ui/controls";
import { http } from "@/lib/api";
import type { SDUIFieldSpec } from "@/stores/use-global-config-store";

export type SDUIPageSpec = {
  title: string;
  description?: string;
  kind: "form" | "table" | "workbench" | "cards";
  submitPath?: string;
  dataPath?: string;
  fields?: SDUIFieldSpec[];
  columns?: { key: string; label: string }[];
  staticRows?: Record<string, unknown>[];
};

export function SchemaFormFields({
  fields,
  values,
  onChange,
}: {
  fields: SDUIFieldSpec[];
  values: Record<string, unknown>;
  onChange: (name: string, val: unknown) => void;
}) {
  return (
    <div className="space-y-3">
      {fields.map((f) => {
        const val = values[f.name] ?? f.default ?? "";
        return (
          <div key={f.name} className="space-y-1.5">
            <Label>{f.label}</Label>
            {f.type === "textarea" ? (
              <Textarea
                value={String(val)}
                placeholder={f.placeholder}
                onChange={(e) => onChange(f.name, e.target.value)}
              />
            ) : f.type === "select" && f.options?.length ? (
              <Select value={String(val || f.options[0])} onValueChange={(v) => onChange(f.name, v)}>
                <SelectTrigger>
                  <SelectValue placeholder={f.placeholder || "请选择"} />
                </SelectTrigger>
                <SelectContent>
                  {f.options.map((opt) => (
                    <SelectItem key={opt} value={opt}>
                      {opt}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : f.type === "switch" ? (
              <div className="pt-1">
                <Switch checked={Boolean(val)} onCheckedChange={(checked) => onChange(f.name, checked)} />
              </div>
            ) : (
              <Input
                type={f.type === "number" ? "number" : "text"}
                value={String(val)}
                placeholder={f.placeholder}
                onChange={(e) => onChange(f.name, f.type === "number" ? Number(e.target.value) : e.target.value)}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}

export function SchemaPageRenderer({ extId, spec }: { extId: string; spec: SDUIPageSpec }) {
  const [formValues, setFormValues] = useState<Record<string, unknown>>(() => {
    const init: Record<string, unknown> = {};
    for (const f of spec.fields || []) {
      if (f.default !== undefined) init[f.name] = f.default;
    }
    return init;
  });
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<unknown>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!spec.submitPath) {
      toast.info("当前示范表单未配置提交地址");
      return;
    }
    setSubmitting(true);
    try {
      const target = spec.submitPath.startsWith("/") ? spec.submitPath : `/api/v1/ext/${extId}/proxy/${spec.submitPath}`;
      const res = await http.post<unknown>(target, formValues);
      setResult(res);
      toast.success("执行成功");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "提交失败");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-start justify-between gap-4">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-semibold tracking-tight">{spec.title}</h1>
            <Badge variant="secondary">后台扩展 · SDUI</Badge>
          </div>
          {spec.description && <p className="mt-1 text-sm text-muted-foreground">{spec.description}</p>}
        </div>
      </div>

      {spec.kind === "cards" && (
        <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {(spec.staticRows || []).map((row, i) => (
            <Card key={i}>
              <CardHeader>
                <div className="flex items-center justify-between gap-2">
                  <CardTitle>{String(row.name || `条目 ${i + 1}`)}</CardTitle>
                  {Boolean(row.category) && <Badge variant="outline">{String(row.category)}</Badge>}
                </div>
              </CardHeader>
              <CardContent className="space-y-3">
                <p className="text-sm text-muted-foreground leading-relaxed">{String(row.template || row.description || "")}</p>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    void navigator.clipboard.writeText(String(row.template || ""));
                    toast.success("已复制模板到剪贴板，可直接粘贴到画布提示词节点");
                  }}
                >
                  <Copy className="h-3.5 w-3.5" />
                  复制模板
                </Button>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {(spec.kind === "form" || spec.kind === "workbench") && (
        <Card className="max-w-2xl">
          <CardHeader>
            <CardTitle>参数表单</CardTitle>
            <CardDescription>表单字段由扩展后端动态下发</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleSubmit} className="space-y-4">
              <SchemaFormFields
                fields={spec.fields || []}
                values={formValues}
                onChange={(k, v) => setFormValues((prev) => ({ ...prev, [k]: v }))}
              />
              <Button type="submit" disabled={submitting}>
                <Play className="h-4 w-4" />
                {submitting ? "执行中..." : "提交运行"}
              </Button>
            </form>
            {result !== null && (
              <pre className="mt-4 overflow-auto rounded-lg bg-muted p-3 text-xs">{JSON.stringify(result, null, 2)}</pre>
            )}
          </CardContent>
        </Card>
      )}

      {spec.kind === "table" && (
        <Card>
          <CardContent className="p-0 overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="border-b border-border bg-muted/50 text-left">
                <tr>
                  {(spec.columns || []).map((col) => (
                    <th key={col.key} className="px-4 py-3 font-medium text-muted-foreground">
                      {col.label}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {(spec.staticRows || []).map((row, idx) => (
                  <tr key={idx} className="border-b border-border last:border-0">
                    {(spec.columns || []).map((col) => (
                      <td key={col.key} className="px-4 py-3">
                        {String(row[col.key] ?? "—")}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
