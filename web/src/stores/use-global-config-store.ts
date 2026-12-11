import { create } from "zustand";
import { ApiError } from "@/lib/api";

export type AppearanceConfig = {
  brandName: string;
  brandSlug: string;
  tagline: string;
  logoUrl: string;
  faviconUrl: string;
  primaryColor: string;
  seoTitle: string;
  seoDescription: string;
  defaultTheme: "system" | "light" | "dark";
  homepageUrl: string;
};

export type AuthConfig = {
  registrationEnabled: boolean;
  sessionTtlHours: number;
  passwordMinLength: number;
};

export type LimitsConfig = {
  activeTaskLimit: number;
  resourceUploadMB: number;
  storedFileGB: number;
  avatarMaxMB: number;
  attachmentMaxMB: number;
  maxCanvasNodes: number;
};

export type BillingConfig = {
  creditsEnabled: boolean;
  currency: string;
  usdCnyRate: number;
  creditScale: number;
  signupBonusMicrocredits: number;
  checkinBonusMicrocredits: number;
};

export type DefaultsConfig = {
  aspectRatios: string[];
  imageResolutions: string[];
  videoResolutions: string[];
  pagination: { default: number; assets: number; admin: number };
};

export type ExtensionNavEntry = {
  id: string;
  extId: string;
  scope: "workspace" | "admin";
  group: string;
  title: string;
  icon: string;
  path: string;
  renderMode: "sdui" | "sandbox";
  schemaPath?: string;
  sandboxUrl?: string;
};

export type SDUIFieldSpec = {
  name: string;
  label: string;
  type: "text" | "textarea" | "number" | "select" | "switch";
  required?: boolean;
  placeholder?: string;
  default?: unknown;
  options?: string[];
};

export type ExtensionCanvasNodeSchema = {
  type: string;
  extId: string;
  title: string;
  description?: string;
  icon?: string;
  actionPath?: string;
  fields: SDUIFieldSpec[];
};

export type SessionUser = {
  id: string;
  username: string;
  email?: string;
  displayName: string;
  role: "admin" | "user";
  status: "active" | "disabled";
  avatarUrl?: string;
  lastCheckinDate?: string;
};

export type CreditAccount = {
  userId: string;
  balanceMicrocredits: number;
  frozenMicrocredits: number;
  availableMicrocredits: number;
};

export type BootstrapPayload = {
  revision: string;
  appearance: AppearanceConfig;
  outboundUserAgent: string;
  auth: AuthConfig;
  features: Record<string, boolean>;
  limits: LimitsConfig;
  billing: BillingConfig;
  storage: { driver: string; publicBaseUrl: string };
  defaults: DefaultsConfig;
  extensions: {
    workspaceNav: ExtensionNavEntry[];
    adminNav: ExtensionNavEntry[];
    canvasNodes: ExtensionCanvasNodeSchema[];
  };
  session: { user: SessionUser; account: CreditAccount } | null;
};

const defaultBootstrap: BootstrapPayload = {
  revision: "init",
  appearance: {
    brandName: "HuabuTV Canvas",
    brandSlug: "huabutv-canvas",
    tagline: "轻量可扩展的 AI 无限画布底座",
    logoUrl: "",
    faviconUrl: "",
    primaryColor: "#2563eb",
    seoTitle: "HuabuTV Canvas",
    seoDescription: "轻量、开源、可扩展的 AI 无限画布底座",
    defaultTheme: "system",
    homepageUrl: "",
  },
  outboundUserAgent: "huabutv-canvas/1.0",
  auth: { registrationEnabled: true, sessionTtlHours: 168, passwordMinLength: 8 },
  features: { canvas: true, excalidraw: true, assets: true, tasks: true, wallet: true, extensions: true },
  limits: { activeTaskLimit: 5, resourceUploadMB: 50, storedFileGB: 10, avatarMaxMB: 5, attachmentMaxMB: 20, maxCanvasNodes: 500 },
  billing: { creditsEnabled: true, currency: "CNY", usdCnyRate: 7.2, creditScale: 1_000_000, signupBonusMicrocredits: 10_000_000, checkinBonusMicrocredits: 1_000_000 },
  storage: { driver: "local", publicBaseUrl: "" },
  defaults: {
    aspectRatios: ["1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"],
    imageResolutions: ["1k", "2k", "4k"],
    videoResolutions: ["480p", "720p", "1080p"],
    pagination: { default: 20, assets: 40, admin: 20 },
  },
  extensions: { workspaceNav: [], adminNav: [], canvasNodes: [] },
  session: null,
};

type ThemeMode = "light" | "dark";

function resolveTheme(defaultTheme: AppearanceConfig["defaultTheme"]): ThemeMode {
  try {
    const saved = localStorage.getItem("huabutv:theme");
    if (saved === "dark" || saved === "light") return saved;
  } catch {
    // ignore
  }
  if (defaultTheme === "dark" || defaultTheme === "light") return defaultTheme;
  if (typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches) return "dark";
  return "light";
}

function applyAppearanceToDOM(appearance: AppearanceConfig, theme: ThemeMode) {
  if (typeof document === "undefined") return;
  document.title = appearance.seoTitle || appearance.brandName || "AI Canvas";
  document.documentElement.classList.toggle("dark", theme === "dark");
  if (appearance.primaryColor && /^#[0-9a-fA-F]{3,8}$/.test(appearance.primaryColor)) {
    document.documentElement.style.setProperty("--primary", appearance.primaryColor);
    document.documentElement.style.setProperty("--ring", appearance.primaryColor);
  }
  try {
    localStorage.setItem("huabutv:brand_name", appearance.brandName);
  } catch {
    // ignore
  }
}

type GlobalConfigState = {
  hydrated: boolean;
  loading: boolean;
  etag: string | null;
  theme: ThemeMode;
  config: BootstrapPayload;
  bootstrap: (force?: boolean) => Promise<BootstrapPayload>;
  setTheme: (theme: ThemeMode) => void;
  toggleTheme: () => void;
  clearSession: () => void;
};

let inflight: Promise<BootstrapPayload> | null = null;

export const useGlobalConfigStore = create<GlobalConfigState>()((set, get) => ({
  hydrated: false,
  loading: false,
  etag: null,
  theme: resolveTheme("system"),
  config: defaultBootstrap,

  bootstrap: async (force = false) => {
    if (inflight && !force) return inflight;
    set({ loading: true });
    const run = (async () => {
      try {
        const headers = new Headers();
        const prevEtag = get().etag;
        if (prevEtag && !force) {
          headers.set("If-None-Match", prevEtag);
        }
        const resp = await fetch("/api/v1/config/bootstrap", {
          method: "GET",
          credentials: "include",
          headers,
        });
        if (resp.status === 304) {
          set({ hydrated: true, loading: false });
          return get().config;
        }
        const env = (await resp.json()) as { code: number; data: BootstrapPayload; msg: string; reason?: string };
        if (!resp.ok || env.code !== 0) {
          throw new ApiError(env.msg || "加载全局配置失败", resp.status, env.code, env.reason || "bootstrap_failed");
        }
        const nextEtag = resp.headers.get("ETag");
        const theme = resolveTheme(env.data.appearance.defaultTheme);
        applyAppearanceToDOM(env.data.appearance, theme);
        set({
          hydrated: true,
          loading: false,
          etag: nextEtag,
          theme,
          config: env.data,
        });
        return env.data;
      } catch (err) {
        set({ hydrated: true, loading: false });
        throw err;
      } finally {
        inflight = null;
      }
    })();
    inflight = run;
    return run;
  },

  setTheme: (theme) => {
    try {
      localStorage.setItem("huabutv:theme", theme);
    } catch {
      // ignore
    }
    applyAppearanceToDOM(get().config.appearance, theme);
    set({ theme });
  },

  toggleTheme: () => {
    const next = get().theme === "dark" ? "light" : "dark";
    get().setTheme(next);
  },

  clearSession: () => {
    set((state) => ({
      etag: null,
      config: { ...state.config, session: null },
    }));
  },
}));
