import { lazy, Suspense, useEffect, useRef, useState } from "react";
import {
  Cloud,
  Image as ImageIcon,
  Link2,
  PenTool,
  Play,
  Plus,
  Puzzle,
  Redo2,
  Save,
  Sparkles,
  Trash2,
  Type,
  Undo2,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/card";
import { Input, Textarea } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/controls";
import { SchemaFormFields } from "@/components/sdui/schema-page-renderer";
import { http } from "@/lib/api";
import { formatCredits } from "@/lib/utils";
import { useCanvasStore, type CanvasNode, type CanvasProjectSummary } from "@/stores/use-canvas-store";
import { useGlobalConfigStore, type ExtensionCanvasNodeSchema } from "@/stores/use-global-config-store";

// Excalidraw is strictly lazy-loaded ONLY when the user opens a whiteboard node.
const ExcalidrawModal = lazy(() => import("./excalidraw-modal"));

type ModelItem = {
  id: string;
  displayName: string;
  modelKey: string;
  capability: string;
  priceMicrocredits: number;
};

export function CanvasWorkspace() {
  const config = useGlobalConfigStore((s) => s.config);
  const bootstrap = useGlobalConfigStore((s) => s.bootstrap);

  const projectId = useCanvasStore((s) => s.projectId);
  const title = useCanvasStore((s) => s.title);
  const nodes = useCanvasStore((s) => s.nodes);
  const edges = useCanvasStore((s) => s.edges);
  const selectedId = useCanvasStore((s) => s.selectedId);
  const saveState = useCanvasStore((s) => s.saveState);
  const loadProject = useCanvasStore((s) => s.loadProject);
  const setTitle = useCanvasStore((s) => s.setTitle);
  const selectNode = useCanvasStore((s) => s.selectNode);
  const addNode = useCanvasStore((s) => s.addNode);
  const updateNode = useCanvasStore((s) => s.updateNode);
  const removeNode = useCanvasStore((s) => s.removeNode);
  const connectNodes = useCanvasStore((s) => s.connectNodes);
  const removeEdge = useCanvasStore((s) => s.removeEdge);
  const undo = useCanvasStore((s) => s.undo);
  const redo = useCanvasStore((s) => s.redo);
  const saveToCloud = useCanvasStore((s) => s.saveToCloud);

  const [projects, setProjects] = useState<CanvasProjectSummary[]>([]);
  const [models, setModels] = useState<ModelItem[]>([]);
  const [pan, setPan] = useState({ x: 80, y: 60 });
  const [zoom, setZoom] = useState(1);
  const [connectFrom, setConnectFrom] = useState<string | null>(null);
  const [activeBoardNodeId, setActiveBoardNodeId] = useState<string | null>(null);

  const panDragRef = useRef<{ startX: number; startY: number; origX: number; origY: number } | null>(null);
  const nodeDragRef = useRef<{ id: string; startX: number; startY: number; origX: number; origY: number } | null>(null);

  useEffect(() => {
    void (async () => {
      try {
        const [{ canvases }, { models: mdlList }] = await Promise.all([
          http.get<{ canvases: CanvasProjectSummary[] }>(`/api/v1/canvases?pageSize=${config.defaults.pagination.default}`),
          http.get<{ models: ModelItem[] }>("/api/v1/models"),
        ]);
        setModels(mdlList || []);
        if (canvases && canvases.length > 0) {
          setProjects(canvases);
          await loadProject(canvases[0].id);
        } else {
          const created = await http.post<CanvasProjectSummary>("/api/v1/canvases", { title: "我的第一个画布" });
          setProjects([created]);
          await loadProject(created.id);
        }
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "加载画布失败");
      }
    })();
  }, [config.defaults.pagination.default, loadProject]);

  const handleCreateProject = async () => {
    try {
      const created = await http.post<CanvasProjectSummary>("/api/v1/canvases", { title: `画布 ${projects.length + 1}` });
      setProjects((prev) => [created, ...prev]);
      await loadProject(created.id);
      toast.success("已新建画布");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "新建失败");
    }
  };

  const handleSave = async () => {
    try {
      await saveToCloud();
      setProjects((prev) => prev.map((p) => (p.id === projectId ? { ...p, title } : p)));
      toast.success("画布已保存到云端");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "保存失败");
    }
  };

  const createNewNode = (kind: CanvasNode["kind"], extra?: Partial<CanvasNode>) => {
    if (nodes.length >= config.limits.maxCanvasNodes) {
      toast.error(`单画布节点数已达全局上限（${config.limits.maxCanvasNodes}）`);
      return;
    }
    const offset = (nodes.length % 8) * 28;
    const base: CanvasNode = {
      id: `node_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
      kind,
      title:
        kind === "text"
          ? "文本 / 提示词"
          : kind === "media"
            ? "媒体展示"
            : kind === "generator"
              ? "AI 生成节点"
              : kind === "excalidraw"
                ? "Excalidraw 手绘白板"
                : "扩展节点",
      x: Math.round((-pan.x + 120) / zoom) + offset,
      y: Math.round((-pan.y + 80) / zoom) + offset,
      width: kind === "generator" ? 320 : 280,
      height: kind === "generator" ? 260 : 200,
      data:
        kind === "generator"
          ? {
              modelId: models[0]?.id || "",
              prompt: "",
              aspectRatio: config.defaults.aspectRatios[0] || "16:9",
              resolution: config.defaults.videoResolutions[0] || "720p",
              status: "idle",
            }
          : kind === "excalidraw"
            ? { elements: [] }
            : { text: "" },
      ...extra,
    };
    addNode(base);
  };

  const runGeneratorNode = async (node: CanvasNode) => {
    const modelId = String(node.data.modelId || models[0]?.id || "");
    const prompt = String(node.data.prompt || "").trim();
    if (!modelId) {
      toast.error("请先在管理后台配置并启用至少一个 AI 模型渠道");
      return;
    }
    if (!prompt) {
      toast.error("请先输入生成提示词");
      return;
    }
    updateNode(node.id, { data: { ...node.data, status: "running", progress: 10, errorMsg: "" } });
    try {
      const idemKey = `cvs:${projectId}:${node.id}:${Date.now()}`;
      const { task } = await http.post<{ task: { id: string } }>("/api/v1/tasks", {
        idempotencyKey: idemKey,
        modelId,
        prompt,
        params: {
          aspectRatio: String(node.data.aspectRatio || config.defaults.aspectRatios[0] || "16:9"),
          resolution: String(node.data.resolution || config.defaults.videoResolutions[0] || "720p"),
        },
      });
      const es = new EventSource(`/api/v1/tasks/${task.id}/events`, { withCredentials: true });
      es.onmessage = (ev) => {
        try {
          const parsed = JSON.parse(ev.data) as { status: string; progress: number; message?: string; result?: { text?: string; mediaUrls?: string[] } };
          updateNode(node.id, {
            data: {
              ...useCanvasStore.getState().nodes.find((n) => n.id === node.id)?.data,
              status: parsed.status,
              progress: parsed.progress,
              errorMsg: parsed.status === "failed" ? parsed.message : "",
              outputText: parsed.result?.text || "",
              outputUrls: parsed.result?.mediaUrls || [],
            },
          });
          if (parsed.status === "succeeded" || parsed.status === "failed" || parsed.status === "cancelled") {
            es.close();
            void bootstrap(true);
          }
        } catch {
          // ignore
        }
      };
      es.onerror = () => es.close();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "提交生成任务失败";
      updateNode(node.id, { data: { ...node.data, status: "failed", errorMsg: msg } });
      toast.error(msg);
    }
  };

  const onStagePointerDown = (e: React.PointerEvent) => {
    if ((e.target as HTMLElement).closest("[data-canvas-node='true']")) return;
    selectNode(null);
    setConnectFrom(null);
    panDragRef.current = { startX: e.clientX, startY: e.clientY, origX: pan.x, origY: pan.y };
  };

  const onStagePointerMove = (e: React.PointerEvent) => {
    if (nodeDragRef.current) {
      const d = nodeDragRef.current;
      const nx = Math.round(d.origX + (e.clientX - d.startX) / zoom);
      const ny = Math.round(d.origY + (e.clientY - d.startY) / zoom);
      updateNode(d.id, { x: nx, y: ny });
      return;
    }
    if (panDragRef.current) {
      const p = panDragRef.current;
      setPan({ x: p.origX + (e.clientX - p.startX), y: p.origY + (e.clientY - p.startY) });
    }
  };

  const onStagePointerUp = () => {
    panDragRef.current = null;
    nodeDragRef.current = null;
  };

  const activeBoardNode = activeBoardNodeId ? nodes.find((n) => n.id === activeBoardNodeId) : null;
  const extNodeSchemas: ExtensionCanvasNodeSchema[] = config.extensions.canvasNodes || [];

  return (
    <div className="flex h-full w-full flex-col overflow-hidden">
      {/* Top Bar */}
      <header className="flex h-13 shrink-0 items-center justify-between gap-3 border-b border-border bg-card px-4">
        <div className="flex items-center gap-2 min-w-0">
          <Select value={projectId || ""} onValueChange={(id) => void loadProject(id)}>
            <SelectTrigger className="w-44 h-8 text-xs">
              <SelectValue placeholder="选择画布" />
            </SelectTrigger>
            <SelectContent>
              {projects.map((p) => (
                <SelectItem key={p.id} value={p.id}>
                  {p.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Input value={title} onChange={(e) => setTitle(e.target.value)} className="h-8 w-44 text-xs" />
          <Button size="sm" variant="outline" onClick={handleCreateProject}>
            <Plus className="h-3.5 w-3.5" />
            新建
          </Button>
        </div>

        <div className="flex items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => createNewNode("text")}>
            <Type className="h-3.5 w-3.5" />
            文本
          </Button>
          <Button size="sm" variant="outline" onClick={() => createNewNode("media")}>
            <ImageIcon className="h-3.5 w-3.5" />
            媒体
          </Button>
          <Button size="sm" variant="outline" onClick={() => createNewNode("generator")}>
            <Sparkles className="h-3.5 w-3.5" />
            AI 生成
          </Button>
          {config.features.excalidraw !== false && (
            <Button size="sm" variant="outline" onClick={() => createNewNode("excalidraw")}>
              <PenTool className="h-3.5 w-3.5" />
              Excalidraw 白板
            </Button>
          )}
          {extNodeSchemas.map((schema) => (
            <Button
              key={schema.type}
              size="sm"
              variant="secondary"
              onClick={() =>
                createNewNode("extension", {
                  title: schema.title,
                  data: { extType: schema.type, values: {} },
                })
              }
            >
              <Puzzle className="h-3.5 w-3.5" />
              {schema.title}
            </Button>
          ))}
        </div>

        <div className="flex items-center gap-1.5">
          <Button size="icon" variant="ghost" className="h-8 w-8" onClick={undo} title="撤销">
            <Undo2 className="h-4 w-4" />
          </Button>
          <Button size="icon" variant="ghost" className="h-8 w-8" onClick={redo} title="重做">
            <Redo2 className="h-4 w-4" />
          </Button>
          <Button size="icon" variant="ghost" className="h-8 w-8" onClick={() => setZoom((z) => Math.max(0.4, +(z - 0.1).toFixed(2)))}>
            <ZoomOut className="h-4 w-4" />
          </Button>
          <span className="w-11 text-center text-xs text-muted-foreground">{Math.round(zoom * 100)}%</span>
          <Button size="icon" variant="ghost" className="h-8 w-8" onClick={() => setZoom((z) => Math.min(2, +(z + 0.1).toFixed(2)))}>
            <ZoomIn className="h-4 w-4" />
          </Button>
          <Badge variant={saveState === "saved" ? "success" : "secondary"} className="mx-1">
            <Cloud className="mr-1 h-3 w-3" />
            {saveState === "saved" ? "已同步" : saveState === "saving" ? "保存中" : "未保存"}
          </Badge>
          <Button size="sm" onClick={handleSave} disabled={saveState === "saving"}>
            <Save className="h-3.5 w-3.5" />
            保存
          </Button>
        </div>
      </header>

      {/* Infinite Viewport */}
      <div
        className="relative flex-1 overflow-hidden select-none bg-background"
        style={{
          backgroundImage: "radial-gradient(circle, var(--border) 1px, transparent 1px)",
          backgroundSize: `${24 * zoom}px ${24 * zoom}px`,
          backgroundPosition: `${pan.x}px ${pan.y}px`,
        }}
        onPointerDown={onStagePointerDown}
        onPointerMove={onStagePointerMove}
        onPointerUp={onStagePointerUp}
        onWheel={(e) => {
          if (e.ctrlKey || e.metaKey) {
            e.preventDefault();
            setZoom((z) => Math.min(2, Math.max(0.4, +(z - e.deltaY * 0.001).toFixed(2))));
          } else {
            setPan((p) => ({ x: p.x - e.deltaX, y: p.y - e.deltaY }));
          }
        }}
      >
        <div
          className="absolute inset-0 origin-top-left"
          style={{ transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom})` }}
        >
          {/* SVG Edges */}
          <svg className="pointer-events-none absolute -left-[4000px] -top-[4000px] h-[8000px] w-[8000px] overflow-visible">
            <g transform="translate(4000, 4000)">
              {edges.map((edge) => {
                const a = nodes.find((n) => n.id === edge.from);
                const b = nodes.find((n) => n.id === edge.to);
                if (!a || !b) return null;
                const x1 = a.x + a.width;
                const y1 = a.y + 40;
                const x2 = b.x;
                const y2 = b.y + 40;
                const dx = Math.max(60, Math.abs(x2 - x1) * 0.5);
                const d = `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`;
                return (
                  <path
                    key={edge.id}
                    d={d}
                    fill="none"
                    stroke="var(--primary)"
                    strokeWidth={2}
                    className="pointer-events-auto cursor-pointer opacity-75 hover:opacity-100"
                    onClick={() => removeEdge(edge.id)}
                  />
                );
              })}
            </g>
          </svg>

          {/* Nodes */}
          {nodes.map((node) => {
            const isSelected = selectedId === node.id;
            const extSchema = node.kind === "extension" ? extNodeSchemas.find((s) => s.type === node.data.extType) : undefined;
            return (
              <div
                key={node.id}
                data-canvas-node="true"
                style={{ left: node.x, top: node.y, width: node.width }}
                className={`absolute rounded-xl border bg-card text-card-foreground shadow-sm transition-shadow ${
                  isSelected ? "border-primary ring-2 ring-primary/25 shadow-md" : "border-border"
                }`}
                onPointerDown={(e) => {
                  e.stopPropagation();
                  selectNode(node.id);
                  if (connectFrom && connectFrom !== node.id) {
                    connectNodes(connectFrom, node.id);
                    setConnectFrom(null);
                    toast.success("已连接节点");
                  }
                }}
              >
                <div
                  className="flex cursor-grab items-center justify-between gap-2 rounded-t-xl border-b border-border bg-muted/40 px-3 py-2 active:cursor-grabbing"
                  onPointerDown={(e) => {
                    e.stopPropagation();
                    selectNode(node.id);
                    nodeDragRef.current = { id: node.id, startX: e.clientX, startY: e.clientY, origX: node.x, origY: node.y };
                  }}
                >
                  <input
                    value={node.title}
                    onChange={(e) => updateNode(node.id, { title: e.target.value })}
                    onPointerDown={(e) => e.stopPropagation()}
                    className="min-w-0 flex-1 bg-transparent text-xs font-semibold focus:outline-none"
                  />
                  <div className="flex items-center gap-1" onPointerDown={(e) => e.stopPropagation()}>
                    <button
                      type="button"
                      onClick={() => setConnectFrom((cur) => (cur === node.id ? null : node.id))}
                      className={`rounded p-1 hover:bg-accent ${connectFrom === node.id ? "text-primary" : "text-muted-foreground"}`}
                      title="连接下一个节点"
                    >
                      <Link2 className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => removeNode(node.id)}
                      className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-destructive"
                      title="删除节点"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>

                <div className="p-3 space-y-2.5 text-xs select-text" onPointerDown={(e) => e.stopPropagation()}>
                  {node.kind === "text" && (
                    <Textarea
                      value={String(node.data.text || "")}
                      onChange={(e) => updateNode(node.id, { data: { ...node.data, text: e.target.value } })}
                      placeholder="在这里写分镜脚本、提示词或笔记..."
                      className="min-h-[110px] text-xs"
                    />
                  )}

                  {node.kind === "media" && (
                    <div className="space-y-2">
                      <Input
                        value={String(node.data.url || "")}
                        onChange={(e) => updateNode(node.id, { data: { ...node.data, url: e.target.value } })}
                        placeholder="粘贴图片或资产 URL..."
                        className="h-8 text-xs"
                      />
                      {Boolean(node.data.url) ? (
                        <img src={String(node.data.url)} alt="" className="max-h-44 w-full rounded-md object-contain bg-muted" />
                      ) : (
                        <div className="flex h-28 items-center justify-center rounded-md border border-dashed border-border text-muted-foreground">
                          填入图片地址预览
                        </div>
                      )}
                    </div>
                  )}

                  {node.kind === "excalidraw" && (
                    <div className="space-y-2 text-center">
                      <div className="flex h-24 flex-col items-center justify-center rounded-md border border-dashed border-border bg-muted/30">
                        <PenTool className="mb-1 h-5 w-5 text-primary" />
                        <span className="text-muted-foreground">
                          已保存 {Array.isArray(node.data.elements) ? node.data.elements.length : 0} 个矢量图形
                        </span>
                      </div>
                      <Button size="sm" variant="outline" className="w-full" onClick={() => setActiveBoardNodeId(node.id)}>
                        打开 Excalidraw 白板编辑
                      </Button>
                    </div>
                  )}

                  {node.kind === "generator" && (
                    <div className="space-y-2">
                      <Select
                        value={String(node.data.modelId || models[0]?.id || "")}
                        onValueChange={(v) => updateNode(node.id, { data: { ...node.data, modelId: v } })}
                      >
                        <SelectTrigger className="h-8 text-xs">
                          <SelectValue placeholder={models.length ? "选择 AI 模型" : "请先在后台配置模型"} />
                        </SelectTrigger>
                        <SelectContent>
                          {models.map((m) => (
                            <SelectItem key={m.id} value={m.id}>
                              {m.displayName} ({formatCredits(m.priceMicrocredits, config.billing.creditScale)} 积分)
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      <div className="grid grid-cols-2 gap-1.5">
                        <Select
                          value={String(node.data.aspectRatio || config.defaults.aspectRatios[0] || "16:9")}
                          onValueChange={(v) => updateNode(node.id, { data: { ...node.data, aspectRatio: v } })}
                        >
                          <SelectTrigger className="h-7 text-xs">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            {config.defaults.aspectRatios.map((r) => (
                              <SelectItem key={r} value={r}>
                                {r}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                        <Select
                          value={String(node.data.resolution || config.defaults.videoResolutions[0] || "720p")}
                          onValueChange={(v) => updateNode(node.id, { data: { ...node.data, resolution: v } })}
                        >
                          <SelectTrigger className="h-7 text-xs">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            {config.defaults.videoResolutions.map((res) => (
                              <SelectItem key={res} value={res}>
                                {res}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      </div>
                      <Textarea
                        value={String(node.data.prompt || "")}
                        onChange={(e) => updateNode(node.id, { data: { ...node.data, prompt: e.target.value } })}
                        placeholder="输入生成提示词..."
                        className="min-h-[68px] text-xs"
                      />
                      <Button
                        size="sm"
                        className="w-full"
                        disabled={node.data.status === "running"}
                        onClick={() => void runGeneratorNode(node)}
                      >
                        <Play className="h-3.5 w-3.5" />
                        {node.data.status === "running" ? `生成中 ${Number(node.data.progress || 0)}%` : "运行生成"}
                      </Button>
                      {Boolean(node.data.errorMsg) && <p className="text-destructive">{String(node.data.errorMsg)}</p>}
                      {Boolean(node.data.outputText) && (
                        <div className="max-h-32 overflow-auto rounded bg-muted p-2 whitespace-pre-wrap">
                          {String(node.data.outputText)}
                        </div>
                      )}
                      {Array.isArray(node.data.outputUrls) && node.data.outputUrls.length > 0 && (
                        <img src={String(node.data.outputUrls[0])} alt="" className="max-h-36 w-full rounded object-contain bg-muted" />
                      )}
                    </div>
                  )}

                  {node.kind === "extension" && extSchema && (
                    <SchemaFormFields
                      fields={extSchema.fields}
                      values={(node.data.values as Record<string, unknown>) || {}}
                      onChange={(k, v) =>
                        updateNode(node.id, {
                          data: { ...node.data, values: { ...((node.data.values as Record<string, unknown>) || {}), [k]: v } },
                        })
                      }
                    />
                  )}
                </div>
              </div>
            );
          })}

          {nodes.length === 0 && (
            <div className="pointer-events-none fixed left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 text-center text-sm text-muted-foreground">
              画布空空如也，点击上方工具栏添加「文本」「AI 生成」「Excalidraw 白板」或后台扩展节点开始创作
            </div>
          )}
        </div>
      </div>

      {activeBoardNode && (
        <Suspense
          fallback={
            <div className="fixed inset-0 z-50 flex items-center justify-center bg-background/80 text-sm">
              正在按需加载 Excalidraw 白板引擎...
            </div>
          }
        >
          <ExcalidrawModal
            title={activeBoardNode.title}
            initialElements={(activeBoardNode.data.elements as unknown[]) || []}
            onSave={(elements) => updateNode(activeBoardNode.id, { data: { ...activeBoardNode.data, elements } })}
            onClose={() => setActiveBoardNodeId(null)}
          />
        </Suspense>
      )}
    </div>
  );
}
