import localforage from "localforage";
import { create } from "zustand";
import { http } from "@/lib/api";

export type CanvasNodeKind = "text" | "media" | "generator" | "excalidraw" | "extension";

export type CanvasNode = {
  id: string;
  kind: CanvasNodeKind;
  title: string;
  x: number;
  y: number;
  width: number;
  height: number;
  data: Record<string, unknown>;
};

export type CanvasEdge = {
  id: string;
  from: string;
  to: string;
};

export type CanvasSnapshot = {
  nodes: CanvasNode[];
  edges: CanvasEdge[];
};

export type CanvasProjectSummary = {
  id: string;
  title: string;
  description: string;
  revision: number;
  updatedAt: string;
};

type SaveState = "saved" | "dirty" | "saving" | "error";

// Dedicated per-canvas IndexedDB store (each project is stored under its own key `canvas:<id>`).
const canvasDB = localforage.createInstance({ name: "huabutv-canvas", storeName: "projects" });

let persistTimer: ReturnType<typeof setTimeout> | null = null;
const PERSIST_DEBOUNCE_MS = 350;

type CanvasStore = {
  projectId: string | null;
  title: string;
  revision: number;
  nodes: CanvasNode[];
  edges: CanvasEdge[];
  selectedId: string | null;
  history: CanvasSnapshot[];
  future: CanvasSnapshot[];
  saveState: SaveState;

  loadProject: (id: string) => Promise<void>;
  setTitle: (title: string) => void;
  selectNode: (id: string | null) => void;
  addNode: (node: CanvasNode) => void;
  updateNode: (id: string, patch: Partial<CanvasNode>) => void;
  removeNode: (id: string) => void;
  connectNodes: (from: string, to: string) => void;
  removeEdge: (id: string) => void;
  undo: () => void;
  redo: () => void;
  saveToCloud: () => Promise<void>;
};

function scheduleLocalShardPersist(projectId: string | null, snapshot: CanvasSnapshot) {
  if (!projectId) return;
  if (persistTimer) clearTimeout(persistTimer);
  persistTimer = setTimeout(() => {
    persistTimer = null;
    void canvasDB.setItem(`canvas:${projectId}`, snapshot);
  }, PERSIST_DEBOUNCE_MS);
}

export const useCanvasStore = create<CanvasStore>()((set, get) => {
  const commit = (nextNodes: CanvasNode[], nextEdges: CanvasEdge[], recordHistory = true) => {
    const { projectId, nodes, edges, history } = get();
    const nextHistory = recordHistory ? [...history.slice(-39), { nodes, edges }] : history;
    set({
      nodes: nextNodes,
      edges: nextEdges,
      history: nextHistory,
      future: recordHistory ? [] : get().future,
      saveState: "dirty",
    });
    scheduleLocalShardPersist(projectId, { nodes: nextNodes, edges: nextEdges });
  };

  return {
    projectId: null,
    title: "未命名画布",
    revision: 1,
    nodes: [],
    edges: [],
    selectedId: null,
    history: [],
    future: [],
    saveState: "saved",

    loadProject: async (id) => {
      const p = await http.get<{ id: string; title: string; revision: number; snapshot?: CanvasSnapshot }>(`/api/v1/canvases/${id}`);
      const nodes = Array.isArray(p.snapshot?.nodes) ? p.snapshot.nodes : [];
      const edges = Array.isArray(p.snapshot?.edges) ? p.snapshot.edges : [];
      set({
        projectId: p.id,
        title: p.title,
        revision: p.revision,
        nodes,
        edges,
        selectedId: null,
        history: [],
        future: [],
        saveState: "saved",
      });
      void canvasDB.setItem(`canvas:${p.id}`, { nodes, edges });
    },

    setTitle: (title) => set({ title, saveState: "dirty" }),
    selectNode: (selectedId) => set({ selectedId }),

    addNode: (node) => {
      commit([...get().nodes, node], get().edges);
      set({ selectedId: node.id });
    },

    updateNode: (id, patch) => {
      const next = get().nodes.map((n) => (n.id === id ? { ...n, ...patch } : n));
      commit(next, get().edges, patch.data !== undefined);
    },

    removeNode: (id) => {
      commit(
        get().nodes.filter((n) => n.id !== id),
        get().edges.filter((e) => e.from !== id && e.to !== id),
      );
      if (get().selectedId === id) set({ selectedId: null });
    },

    connectNodes: (from, to) => {
      if (from === to) return;
      if (get().edges.some((e) => e.from === from && e.to === to)) return;
      commit(get().nodes, [...get().edges, { id: `edge_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`, from, to }]);
    },

    removeEdge: (id) => commit(get().nodes, get().edges.filter((e) => e.id !== id)),

    undo: () => {
      const { history, nodes, edges, future, projectId } = get();
      if (!history.length) return;
      const prev = history[history.length - 1];
      set({
        nodes: prev.nodes,
        edges: prev.edges,
        history: history.slice(0, -1),
        future: [{ nodes, edges }, ...future.slice(0, 39)],
        saveState: "dirty",
      });
      scheduleLocalShardPersist(projectId, prev);
    },

    redo: () => {
      const { history, nodes, edges, future, projectId } = get();
      if (!future.length) return;
      const next = future[0];
      set({
        nodes: next.nodes,
        edges: next.edges,
        history: [...history, { nodes, edges }],
        future: future.slice(1),
        saveState: "dirty",
      });
      scheduleLocalShardPersist(projectId, next);
    },

    saveToCloud: async () => {
      const { projectId, title, revision, nodes, edges } = get();
      if (!projectId) return;
      set({ saveState: "saving" });
      try {
        const updated = await http.put<{ revision: number }>(`/api/v1/canvases/${projectId}`, {
          title,
          expectedRevision: revision,
          snapshot: { nodes, edges },
        });
        set({ revision: updated.revision, saveState: "saved" });
      } catch (err) {
        set({ saveState: "error" });
        throw err;
      }
    },
  };
});
