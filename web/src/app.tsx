import { useEffect } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Toaster } from "sonner";
import { AppShell } from "@/components/layout/app-shell";
import { AuthPage } from "@/features/auth/auth-page";
import { CanvasWorkspace } from "@/features/canvas/canvas-workspace";
import { AssetsPage } from "@/features/assets/assets-page";
import { TasksPage } from "@/features/tasks/tasks-page";
import { WalletPage } from "@/features/wallet/wallet-page";
import { ExtensionPage } from "@/features/extensions/extension-page";
import { AdminPage } from "@/features/admin/admin-page";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 30_000, retry: 1 } },
});

function RequireAuth({ children }: { children: React.ReactNode }) {
  const hydrated = useGlobalConfigStore((s) => s.hydrated);
  const user = useGlobalConfigStore((s) => s.config.session?.user);
  if (!hydrated) {
    return <div className="flex h-screen items-center justify-center text-sm text-muted-foreground">正在加载全局配置...</div>;
  }
  if (!user) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

function RequireAdmin({ children }: { children: React.ReactNode }) {
  const user = useGlobalConfigStore((s) => s.config.session?.user);
  if (!user) return <Navigate to="/login" replace />;
  if (user.role !== "admin") return <Navigate to="/canvas" replace />;
  return <>{children}</>;
}

export function App() {
  const bootstrap = useGlobalConfigStore((s) => s.bootstrap);
  const theme = useGlobalConfigStore((s) => s.theme);

  useEffect(() => {
    void bootstrap().catch(() => {});
    const onVisible = () => {
      if (document.visibilityState === "visible") void bootstrap().catch(() => {});
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [bootstrap]);

  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<AuthPage />} />
          <Route
            path="/"
            element={
              <RequireAuth>
                <AppShell />
              </RequireAuth>
            }
          >
            <Route index element={<Navigate to="/canvas" replace />} />
            <Route path="canvas" element={<CanvasWorkspace />} />
            <Route path="assets" element={<AssetsPage />} />
            <Route path="tasks" element={<TasksPage />} />
            <Route path="wallet" element={<WalletPage />} />
            <Route path="ext/:extId/*" element={<ExtensionPage />} />
            <Route
              path="admin"
              element={
                <RequireAdmin>
                  <AdminPage />
                </RequireAdmin>
              }
            />
            <Route
              path="admin/ext/:extId/*"
              element={
                <RequireAdmin>
                  <ExtensionPage />
                </RequireAdmin>
              }
            />
          </Route>
          <Route path="*" element={<Navigate to="/canvas" replace />} />
        </Routes>
      </BrowserRouter>
      <Toaster richColors position="top-right" theme={theme} />
    </QueryClientProvider>
  );
}
