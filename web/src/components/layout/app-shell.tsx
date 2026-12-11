import { Link, Outlet, useLocation, useNavigate } from "react-router-dom";
import {
  Boxes,
  Clapperboard,
  Coins,
  FolderOpen,
  LayoutGrid,
  ListTodo,
  LogOut,
  Moon,
  Puzzle,
  Settings,
  ShieldCheck,
  Sparkles,
  Sun,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/card";
import { http } from "@/lib/api";
import { cn, formatCredits } from "@/lib/utils";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

const iconMap: Record<string, React.ComponentType<{ className?: string }>> = {
  Sparkles,
  Clapperboard,
  Puzzle,
  Boxes,
  LayoutGrid,
  FolderOpen,
  ListTodo,
  Coins,
  Settings,
};

export function AppShell() {
  const location = useLocation();
  const navigate = useNavigate();
  const config = useGlobalConfigStore((s) => s.config);
  const theme = useGlobalConfigStore((s) => s.theme);
  const toggleTheme = useGlobalConfigStore((s) => s.toggleTheme);
  const clearSession = useGlobalConfigStore((s) => s.clearSession);

  const user = config.session?.user;
  const account = config.session?.account;

  const coreNav = [
    { path: "/canvas", label: "无限画布", icon: LayoutGrid, show: config.features.canvas !== false },
    { path: "/assets", label: "资产库", icon: FolderOpen, show: config.features.assets !== false },
    { path: "/tasks", label: "任务中心", icon: ListTodo, show: config.features.tasks !== false },
    { path: "/wallet", label: "积分钱包", icon: Coins, show: config.features.wallet !== false && config.billing.creditsEnabled },
  ].filter((item) => item.show);

  const handleLogout = async () => {
    try {
      await http.post("/api/v1/auth/logout");
    } catch {
      // ignore
    }
    clearSession();
    toast.success("已退出登录");
    navigate("/login");
  };

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background text-foreground">
      <aside className="flex w-60 shrink-0 flex-col border-r border-border bg-card">
        <div className="flex h-14 items-center gap-2.5 border-b border-border px-4">
          {config.appearance.logoUrl ? (
            <img src={config.appearance.logoUrl} alt="" className="h-7 w-7 rounded-md object-cover" />
          ) : (
            <div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary text-xs font-bold text-primary-foreground">
              {config.appearance.brandName.slice(0, 1).toUpperCase()}
            </div>
          )}
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold">{config.appearance.brandName}</div>
            <div className="truncate text-[11px] text-muted-foreground">{config.appearance.tagline}</div>
          </div>
        </div>

        <nav className="flex-1 space-y-5 overflow-y-auto p-3">
          <div className="space-y-1">
            <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">核心工作区</div>
            {coreNav.map((item) => {
              const Icon = item.icon;
              const active = location.pathname === item.path || location.pathname.startsWith(item.path + "/");
              return (
                <Link
                  key={item.path}
                  to={item.path}
                  className={cn(
                    "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors",
                    active ? "bg-primary/10 text-primary" : "text-muted-foreground hover:bg-accent hover:text-foreground",
                  )}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <span className="truncate">{item.label}</span>
                </Link>
              );
            })}
          </div>

          {config.features.extensions !== false && config.extensions.workspaceNav.length > 0 && (
            <div className="space-y-1">
              <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">扩展应用（后台热挂载）</div>
              {config.extensions.workspaceNav.map((nav) => {
                const Icon = iconMap[nav.icon] || Puzzle;
                const active = location.pathname === nav.path;
                return (
                  <Link
                    key={nav.id}
                    to={nav.path}
                    className={cn(
                      "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors",
                      active ? "bg-primary/10 text-primary" : "text-muted-foreground hover:bg-accent hover:text-foreground",
                    )}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    <span className="truncate">{nav.title}</span>
                  </Link>
                );
              })}
            </div>
          )}

          {user?.role === "admin" && (
            <div className="space-y-1">
              <div className="px-2 pb-1 text-[11px] font-medium text-muted-foreground">系统管理</div>
              <Link
                to="/admin"
                className={cn(
                  "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors",
                  location.pathname.startsWith("/admin") ? "bg-primary/10 text-primary" : "text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                <ShieldCheck className="h-4 w-4 shrink-0" />
                <span>管理后台</span>
              </Link>
            </div>
          )}
        </nav>

        <div className="border-t border-border p-3 space-y-2.5">
          {config.billing.creditsEnabled && account && (
            <Link
              to="/wallet"
              className="flex items-center justify-between rounded-lg bg-secondary/70 px-3 py-2 text-xs hover:bg-secondary"
            >
              <span className="text-muted-foreground">可用积分</span>
              <span className="font-semibold text-foreground">
                {formatCredits(account.availableMicrocredits, config.billing.creditScale)}
              </span>
            </Link>
          )}
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0 flex-1">
              <div className="truncate text-xs font-medium">{user?.displayName || user?.username}</div>
              <Badge variant="outline" className="mt-0.5 text-[10px]">
                {user?.role === "admin" ? "管理员" : "成员"}
              </Badge>
            </div>
            <Button variant="ghost" size="icon" onClick={toggleTheme} title="切换明暗主题">
              {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>
            <Button variant="ghost" size="icon" onClick={handleLogout} title="退出登录">
              <LogOut className="h-4 w-4" />
            </Button>
          </div>
        </div>
      </aside>

      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  );
}
