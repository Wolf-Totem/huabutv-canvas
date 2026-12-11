import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Moon, Sparkles, Sun } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input, Label } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/controls";
import { http } from "@/lib/api";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

export function AuthPage() {
  const navigate = useNavigate();
  const config = useGlobalConfigStore((s) => s.config);
  const bootstrap = useGlobalConfigStore((s) => s.bootstrap);
  const theme = useGlobalConfigStore((s) => s.theme);
  const toggleTheme = useGlobalConfigStore((s) => s.toggleTheme);

  const [tab, setTab] = useState<"login" | "register">("login");
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const submitLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    try {
      await http.post("/api/v1/auth/login", { username, password });
      await bootstrap(true);
      toast.success("欢迎回来");
      navigate("/canvas");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "登录失败");
    } finally {
      setSubmitting(false);
    }
  };

  const submitRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (password.length < config.auth.passwordMinLength) {
      toast.error(`密码长度不能少于 ${config.auth.passwordMinLength} 位`);
      return;
    }
    setSubmitting(true);
    try {
      await http.post("/api/v1/auth/register", { username, displayName, password });
      await bootstrap(true);
      toast.success("注册成功，已自动登录");
      navigate("/canvas");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "注册失败");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="relative flex min-h-screen items-center justify-center bg-background p-4">
      <Button variant="ghost" size="icon" className="absolute right-4 top-4" onClick={toggleTheme}>
        {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
      </Button>

      <Card className="w-full max-w-md">
        <CardHeader className="text-center">
          <div className="mx-auto mb-2 flex h-11 w-11 items-center justify-center rounded-xl bg-primary text-primary-foreground">
            <Sparkles className="h-5 w-5" />
          </div>
          <CardTitle className="text-xl">{config.appearance.brandName}</CardTitle>
          <CardDescription>{config.appearance.tagline}</CardDescription>
        </CardHeader>
        <CardContent>
          <Tabs value={tab} onValueChange={(v) => setTab(v as "login" | "register")}>
            <TabsList className="grid w-full grid-cols-2">
              <TabsTrigger value="login">登录</TabsTrigger>
              <TabsTrigger value="register">注册账号</TabsTrigger>
            </TabsList>

            <TabsContent value="login">
              <form onSubmit={submitLogin} className="space-y-4">
                <div className="space-y-1.5">
                  <Label>用户名 / 邮箱</Label>
                  <Input value={username} onChange={(e) => setUsername(e.target.value)} placeholder="请输入用户名" required />
                </div>
                <div className="space-y-1.5">
                  <Label>密码</Label>
                  <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="请输入密码" required />
                </div>
                <Button type="submit" className="w-full" disabled={submitting}>
                  {submitting ? "登录中..." : "立即登录"}
                </Button>
              </form>
            </TabsContent>

            <TabsContent value="register">
              <form onSubmit={submitRegister} className="space-y-4">
                <div className="space-y-1.5">
                  <Label>用户名（3-32 位字母/数字）</Label>
                  <Input value={username} onChange={(e) => setUsername(e.target.value)} placeholder="例如：admin" required />
                </div>
                <div className="space-y-1.5">
                  <Label>昵称（可选）</Label>
                  <Input value={displayName} onChange={(e) => setDisplayName(e.target.value)} placeholder="显示名称" />
                </div>
                <div className="space-y-1.5">
                  <Label>密码（至少 {config.auth.passwordMinLength} 位）</Label>
                  <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="请设置密码" required />
                </div>
                <Button type="submit" className="w-full" disabled={submitting}>
                  {submitting ? "创建中..." : "创建账号（首位注册自动成为管理员）"}
                </Button>
              </form>
            </TabsContent>
          </Tabs>
        </CardContent>
      </Card>
    </div>
  );
}
