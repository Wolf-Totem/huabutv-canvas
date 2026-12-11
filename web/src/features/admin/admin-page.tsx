import { useEffect, useState } from "react";
import { Plus, Save, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle, Badge } from "@/components/ui/card";
import { Input, Label, Textarea } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Switch, Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/controls";
import { http } from "@/lib/api";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

type AdminDomainsPayload = {
  revision: number;
  domains: Record<string, Record<string, unknown>>;
};

export function AdminPage() {
  const globalConfig = useGlobalConfigStore((s) => s.config);
  const bootstrap = useGlobalConfigStore((s) => s.bootstrap);

  const [domains, setDomains] = useState<Record<string, Record<string, unknown>>>({});
  const [channels, setChannels] = useState<Array<{ id: string; name: string; baseUrl: string; hasApiKey: boolean; enabled: boolean }>>([]);
  const [models, setModels] = useState<Array<{ id: string; channelId: string; channelName?: string; modelKey: string; displayName: string; capability: string; protocolId: string; priceMicrocredits: number; enabled: boolean }>>([]);
  const [protocols, setProtocols] = useState<Array<{ id: string; name: string; version: string; capability: string; builtin: boolean; enabled: boolean }>>([]);
  const [extensions, setExtensions] = useState<Array<{ id: string; name: string; version: string; kind: string; baseUrl?: string; enabled: boolean }>>([]);
  const [users, setUsers] = useState<Array<{ id: string; username: string; displayName: string; role: string; status: string }>>([]);

  // Quick-add forms
  const [newChName, setNewChName] = useState("");
  const [newChUrl, setNewChUrl] = useState("https://api.6606.ai");
  const [newChKey, setNewChKey] = useState("");
  const [newMdlChannel, setNewMdlChannel] = useState("");
  const [newMdlKey, setNewMdlKey] = useState("");
  const [newMdlCap, setNewMdlCap] = useState("image");
  const [newMdlProto, setNewMdlProto] = useState("openai-image-v1");
  const [newMdlPrice, setNewMdlPrice] = useState("1000000");
  const [extJson, setExtJson] = useState(`{
  "id": "custom-tool",
  "name": "自定义工具扩展",
  "version": "1.0.0",
  "kind": "sdui",
  "enabled": true,
  "manifest": {
    "description": "后台热注册的自定义扩展",
    "nav": [{ "id": "ext-custom", "scope": "workspace", "group": "extensions", "title": "自定义工具", "icon": "Sparkles", "path": "/ext/custom-tool/home", "renderMode": "sdui", "schemaPath": "home" }],
    "pages": { "home": { "title": "自定义工具台", "kind": "cards", "staticRows": [{ "name": "示例卡片", "category": "测试", "template": "热注册生效，零修改底座代码！" }] } }
  }
}`);

  const loadAll = async () => {
    try {
      const [cfgRes, chRes, mdlRes, protoRes, extRes, usrRes] = await Promise.all([
        http.get<AdminDomainsPayload>("/api/v1/admin/config"),
        http.get<{ channels: typeof channels }>("/api/v1/admin/channels"),
        http.get<{ models: typeof models }>("/api/v1/admin/models"),
        http.get<{ protocols: typeof protocols }>("/api/v1/admin/protocols"),
        http.get<{ extensions: typeof extensions }>("/api/v1/admin/extensions"),
        http.get<{ users: typeof users }>(`/api/v1/admin/users?pageSize=${globalConfig.defaults.pagination.admin}`),
      ]);
      setDomains(cfgRes.domains || {});
      setChannels(chRes.channels || []);
      if (chRes.channels?.length && !newMdlChannel) setNewMdlChannel(chRes.channels[0].id);
      setModels(mdlRes.models || []);
      setProtocols(protoRes.protocols || []);
      setExtensions(extRes.extensions || []);
      setUsers(usrRes.users || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "加载管理后台数据失败");
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  const saveDomain = async (domain: string) => {
    try {
      await http.put(`/api/v1/admin/config/${domain}`, domains[domain]);
      await bootstrap(true);
      toast.success(`全局配置域「${domain}」已保存并同步全站`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "保存失败");
    }
  };

  const setDomainField = (domain: string, key: string, value: unknown) => {
    setDomains((prev) => ({
      ...prev,
      [domain]: { ...(prev[domain] || {}), [key]: value },
    }));
  };

  const appearance = (domains.appearance || {}) as Record<string, string>;
  const authCfg = (domains.auth || {}) as Record<string, unknown>;
  const limitsCfg = (domains.limits || {}) as Record<string, number>;
  const billingCfg = (domains.billing || {}) as Record<string, unknown>;
  const storageCfg = (domains.storage || {}) as Record<string, string>;
  const featuresCfg = (domains.features || {}) as Record<string, boolean>;

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">底座管理后台</h1>
          <p className="text-sm text-muted-foreground">
            全站统一单一配置中心（/api/v1/admin/config/:domain）· 当前默认出站 UA：
            <code className="ml-1 rounded bg-muted px-1.5 py-0.5 text-xs">{globalConfig.outboundUserAgent}</code>
          </p>
        </div>
      </div>

      <Tabs defaultValue="config">
        <TabsList>
          <TabsTrigger value="config">全局配置中心</TabsTrigger>
          <TabsTrigger value="channels">渠道与模型</TabsTrigger>
          <TabsTrigger value="protocols">声明式协议包</TabsTrigger>
          <TabsTrigger value="extensions">扩展热插拔中心</TabsTrigger>
          <TabsTrigger value="users">用户与积分</TabsTrigger>
        </TabsList>

        {/* TAB 1: Unified Global Config Center */}
        <TabsContent value="config" className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>品牌外观与动态 User-Agent（appearance）</CardTitle>
              <CardDescription>修改后全站标题、Logo、品牌色与出站请求头实时生效</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label>品牌名称</Label>
                  <Input value={appearance.brandName || ""} onChange={(e) => setDomainField("appearance", "brandName", e.target.value)} />
                </div>
                <div className="space-y-1">
                  <Label>英文标识（用于默认 UA）</Label>
                  <Input value={appearance.brandSlug || ""} onChange={(e) => setDomainField("appearance", "brandSlug", e.target.value)} />
                </div>
              </div>
              <div className="space-y-1">
                <Label>站点标语</Label>
                <Input value={appearance.tagline || ""} onChange={(e) => setDomainField("appearance", "tagline", e.target.value)} />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label>站点首页地址（自动拼入 UA）</Label>
                  <Input value={appearance.homepageUrl || ""} onChange={(e) => setDomainField("appearance", "homepageUrl", e.target.value)} placeholder="https://app.huabutv.com" />
                </div>
                <div className="space-y-1">
                  <Label>主题主色（Hex）</Label>
                  <Input value={appearance.primaryColor || "#2563eb"} onChange={(e) => setDomainField("appearance", "primaryColor", e.target.value)} />
                </div>
              </div>
              <Button size="sm" onClick={() => void saveDomain("appearance")}>
                <Save className="h-4 w-4" />
                保存外观配置
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>配额与全局限制（limits）</CardTitle>
              <CardDescription>全站上传、存储、并发与画布节点数唯一真相源</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label>单文件上传上限（MB）</Label>
                  <Input type="number" value={limitsCfg.resourceUploadMB ?? 50} onChange={(e) => setDomainField("limits", "resourceUploadMB", Number(e.target.value))} />
                </div>
                <div className="space-y-1">
                  <Label>单账号总容量（GB）</Label>
                  <Input type="number" value={limitsCfg.storedFileGB ?? 10} onChange={(e) => setDomainField("limits", "storedFileGB", Number(e.target.value))} />
                </div>
                <div className="space-y-1">
                  <Label>单用户最大并发任务</Label>
                  <Input type="number" value={limitsCfg.activeTaskLimit ?? 5} onChange={(e) => setDomainField("limits", "activeTaskLimit", Number(e.target.value))} />
                </div>
                <div className="space-y-1">
                  <Label>单画布最大节点数</Label>
                  <Input type="number" value={limitsCfg.maxCanvasNodes ?? 500} onChange={(e) => setDomainField("limits", "maxCanvasNodes", Number(e.target.value))} />
                </div>
              </div>
              <Button size="sm" onClick={() => void saveDomain("limits")}>
                <Save className="h-4 w-4" />
                保存配额限制
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>认证与功能开关（auth / features）</CardTitle>
              <CardDescription>动态控制公开注册与底座核心模块显隐</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex items-center justify-between">
                <Label>开放公开注册</Label>
                <Switch
                  checked={Boolean(authCfg.registrationEnabled)}
                  onCheckedChange={(v) => setDomainField("auth", "registrationEnabled", v)}
                />
              </div>
              <Button size="sm" variant="outline" onClick={() => void saveDomain("auth")}>
                保存认证策略
              </Button>
              <div className="border-t border-border pt-3 space-y-2">
                {Object.entries(featuresCfg).map(([key, enabled]) => (
                  <div key={key} className="flex items-center justify-between text-sm">
                    <span className="font-mono text-xs">{key}</span>
                    <Switch checked={Boolean(enabled)} onCheckedChange={(v) => setDomainField("features", key, v)} />
                  </div>
                ))}
              </div>
              <Button size="sm" onClick={() => void saveDomain("features")}>
                <Save className="h-4 w-4" />
                保存功能开关
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>账务与对象存储（billing / storage）</CardTitle>
              <CardDescription>支持本地磁盘或兼容 S3 / Cloudflare R2 / 阿里云 OSS</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="flex items-center justify-between">
                <Label>启用积分计费系统</Label>
                <Switch
                  checked={Boolean(billingCfg.creditsEnabled)}
                  onCheckedChange={(v) => setDomainField("billing", "creditsEnabled", v)}
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label>新用户注册赠送（微积分）</Label>
                  <Input
                    type="number"
                    value={Number(billingCfg.signupBonusMicrocredits ?? 0)}
                    onChange={(e) => setDomainField("billing", "signupBonusMicrocredits", Number(e.target.value))}
                  />
                </div>
                <div className="space-y-1">
                  <Label>每日签到赠送（微积分）</Label>
                  <Input
                    type="number"
                    value={Number(billingCfg.checkinBonusMicrocredits ?? 0)}
                    onChange={(e) => setDomainField("billing", "checkinBonusMicrocredits", Number(e.target.value))}
                  />
                </div>
              </div>
              <Button size="sm" variant="outline" onClick={() => void saveDomain("billing")}>
                保存账务配置
              </Button>

              <div className="border-t border-border pt-3 space-y-2">
                <Label>存储驱动（local / s3）</Label>
                <Select value={storageCfg.driver || "local"} onValueChange={(v) => setDomainField("storage", "driver", v)}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="local">local（本地磁盘）</SelectItem>
                    <SelectItem value="s3">s3（兼容 R2 / 阿里云 OSS / MinIO）</SelectItem>
                  </SelectContent>
                </Select>
                {storageCfg.driver === "s3" && (
                  <div className="grid grid-cols-2 gap-2 pt-1">
                    <Input placeholder="Endpoint URL" value={storageCfg.endpoint || ""} onChange={(e) => setDomainField("storage", "endpoint", e.target.value)} />
                    <Input placeholder="Bucket" value={storageCfg.bucket || ""} onChange={(e) => setDomainField("storage", "bucket", e.target.value)} />
                    <Input placeholder="AccessKeyID" value={storageCfg.accessKeyId || ""} onChange={(e) => setDomainField("storage", "accessKeyId", e.target.value)} />
                    <Input type="password" placeholder="SecretAccessKey" value={storageCfg.secretAccessKey || ""} onChange={(e) => setDomainField("storage", "secretAccessKey", e.target.value)} />
                    <Input className="col-span-2" placeholder="公网访问域名（如 https://m.example.com）" value={storageCfg.publicBaseUrl || ""} onChange={(e) => setDomainField("storage", "publicBaseUrl", e.target.value)} />
                  </div>
                )}
              </div>
              <Button size="sm" onClick={() => void saveDomain("storage")}>
                <Save className="h-4 w-4" />
                保存存储配置
              </Button>
            </CardContent>
          </Card>
        </TabsContent>

        {/* TAB 2: Channels & Models */}
        <TabsContent value="channels" className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>上游 API 渠道</CardTitle>
              <CardDescription>支持自定义网关（如 6606.ai / OpenAI / Gemini），密钥使用 HKDF+AES-GCM 加密落盘</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid gap-2">
                <Input placeholder="渠道名称（如 创无界主线）" value={newChName} onChange={(e) => setNewChName(e.target.value)} />
                <Input placeholder="Base URL（如 https://api.6606.ai）" value={newChUrl} onChange={(e) => setNewChUrl(e.target.value)} />
                <Input type="password" placeholder="API Key" value={newChKey} onChange={(e) => setNewChKey(e.target.value)} />
                <Button
                  size="sm"
                  onClick={async () => {
                    try {
                      await http.post("/api/v1/admin/channels", { name: newChName, baseUrl: newChUrl, apiKey: newChKey, enabled: true });
                      setNewChName("");
                      setNewChKey("");
                      toast.success("渠道已添加");
                      await loadAll();
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : "添加失败");
                    }
                  }}
                >
                  <Plus className="h-4 w-4" />
                  添加渠道
                </Button>
              </div>
              <div className="divide-y divide-border pt-2">
                {channels.map((ch) => (
                  <div key={ch.id} className="flex items-center justify-between py-2 text-sm">
                    <div>
                      <div className="font-medium">{ch.name}</div>
                      <div className="text-xs text-muted-foreground">{ch.baseUrl}</div>
                    </div>
                    <Button size="icon" variant="ghost" className="text-destructive" onClick={() => void http.delete(`/api/v1/admin/channels/${ch.id}`).then(loadAll)}>
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>已发布模型目录</CardTitle>
              <CardDescription>将渠道模型绑定到声明式协议包即可立即可用</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-2 gap-2">
                <Select value={newMdlChannel} onValueChange={setNewMdlChannel}>
                  <SelectTrigger>
                    <SelectValue placeholder="选择渠道" />
                  </SelectTrigger>
                  <SelectContent>
                    {channels.map((c) => (
                      <SelectItem key={c.id} value={c.id}>
                        {c.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Input placeholder="模型名（如 gpt-4o-mini）" value={newMdlKey} onChange={(e) => setNewMdlKey(e.target.value)} />
                <Select value={newMdlCap} onValueChange={setNewMdlCap}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="text">text（文本）</SelectItem>
                    <SelectItem value="image">image（图片）</SelectItem>
                    <SelectItem value="video">video（视频）</SelectItem>
                    <SelectItem value="audio">audio（音频）</SelectItem>
                  </SelectContent>
                </Select>
                <Select value={newMdlProto} onValueChange={setNewMdlProto}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {protocols.map((p) => (
                      <SelectItem key={p.id} value={p.id}>
                        {p.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Input type="number" placeholder="单次微积分（1000000=1积分）" value={newMdlPrice} onChange={(e) => setNewMdlPrice(e.target.value)} className="col-span-2" />
                <Button
                  size="sm"
                  className="col-span-2"
                  onClick={async () => {
                    try {
                      await http.post("/api/v1/admin/models", {
                        channelId: newMdlChannel,
                        modelKey: newMdlKey,
                        displayName: newMdlKey,
                        capability: newMdlCap,
                        protocolId: newMdlProto,
                        priceMicrocredits: Number(newMdlPrice) || 0,
                        enabled: true,
                      });
                      setNewMdlKey("");
                      toast.success("模型已上线");
                      await loadAll();
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : "保存失败");
                    }
                  }}
                >
                  <Plus className="h-4 w-4" />
                  上线模型
                </Button>
              </div>
              <div className="divide-y divide-border pt-2">
                {models.map((m) => (
                  <div key={m.id} className="flex items-center justify-between py-2 text-sm">
                    <div>
                      <div className="font-medium">
                        {m.displayName} <Badge variant="outline">{m.capability}</Badge>
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {m.channelName} · 协议：{m.protocolId}
                      </div>
                    </div>
                    <Button size="icon" variant="ghost" className="text-destructive" onClick={() => void http.delete(`/api/v1/admin/models/${m.id}`).then(loadAll)}>
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        {/* TAB 3: Protocols */}
        <TabsContent value="protocols">
          <div className="grid gap-4 md:grid-cols-2">
            {protocols.map((p) => (
              <Card key={p.id}>
                <CardHeader>
                  <div className="flex items-center justify-between">
                    <CardTitle>{p.name}</CardTitle>
                    <Badge variant={p.builtin ? "secondary" : "default"}>{p.builtin ? "内置" : "扩展"}</Badge>
                  </div>
                  <CardDescription>
                    ID: {p.id} · 能力: {p.capability} · 版本: {p.version}
                  </CardDescription>
                </CardHeader>
              </Card>
            ))}
          </div>
        </TabsContent>

        {/* TAB 4: Extensions Hot-Plug Center */}
        <TabsContent value="extensions" className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>已注册扩展（零改底座热挂载）</CardTitle>
              <CardDescription>支持 SDUI 后台驱动页面、Sidecar 伴生服务与 Sandbox 沙箱微前端</CardDescription>
            </CardHeader>
            <CardContent className="divide-y divide-border">
              {extensions.map((ext) => (
                <div key={ext.id} className="flex items-center justify-between py-3 text-sm">
                  <div>
                    <div className="font-medium flex items-center gap-2">
                      {ext.name}
                      <Badge variant="outline">{ext.kind}</Badge>
                      <Badge variant={ext.enabled ? "success" : "secondary"}>{ext.enabled ? "已启用" : "已停用"}</Badge>
                    </div>
                    <div className="text-xs text-muted-foreground">ID: {ext.id} {ext.baseUrl ? `· ${ext.baseUrl}` : ""}</div>
                  </div>
                  <Button
                    size="icon"
                    variant="ghost"
                    className="text-destructive"
                    onClick={async () => {
                      await http.delete(`/api/v1/admin/extensions/${ext.id}`);
                      await Promise.all([loadAll(), bootstrap(true)]);
                      toast.success("已卸载扩展");
                    }}
                  >
                    <Trash2 className="h-4 w-4" />
                  </Button>
                </div>
              ))}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>热注册新扩展（JSON 清单）</CardTitle>
              <CardDescription>提交后无需重启或发版，侧边栏和画布节点立即自动生效</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <Textarea value={extJson} onChange={(e) => setExtJson(e.target.value)} className="min-h-[240px] font-mono text-xs" />
              <Button
                onClick={async () => {
                  try {
                    const parsed = JSON.parse(extJson);
                    await http.post("/api/v1/admin/extensions", parsed);
                    await Promise.all([loadAll(), bootstrap(true)]);
                    toast.success("扩展已热注册，左侧菜单已自动刷新");
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : "JSON 格式或注册失败");
                  }
                }}
              >
                <Plus className="h-4 w-4" />
                立即热注册
              </Button>
            </CardContent>
          </Card>
        </TabsContent>

        {/* TAB 5: Users */}
        <TabsContent value="users">
          <Card>
            <CardContent className="p-0 overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="border-b border-border bg-muted/50 text-left">
                  <tr>
                    <th className="px-4 py-3 font-medium text-muted-foreground">用户名</th>
                    <th className="px-4 py-3 font-medium text-muted-foreground">昵称</th>
                    <th className="px-4 py-3 font-medium text-muted-foreground">角色</th>
                    <th className="px-4 py-3 font-medium text-muted-foreground">状态</th>
                    <th className="px-4 py-3 font-medium text-muted-foreground">快捷操作</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => (
                    <tr key={u.id} className="border-b border-border last:border-0">
                      <td className="px-4 py-3 font-medium">{u.username}</td>
                      <td className="px-4 py-3">{u.displayName}</td>
                      <td className="px-4 py-3">
                        <Badge variant={u.role === "admin" ? "default" : "outline"}>{u.role}</Badge>
                      </td>
                      <td className="px-4 py-3">
                        <Badge variant={u.status === "active" ? "success" : "destructive"}>{u.status}</Badge>
                      </td>
                      <td className="px-4 py-3 flex items-center gap-2">
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={async () => {
                            await http.post(`/api/v1/admin/users/${u.id}/credits`, {
                              deltaMicrocredits: 10 * globalConfig.billing.creditScale,
                              summary: "管理员快捷发放 10 积分",
                            });
                            await bootstrap(true);
                            toast.success(`已为 ${u.username} 发放 10 积分`);
                          }}
                        >
                          +10 积分
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={async () => {
                            try {
                              await http.patch(`/api/v1/admin/users/${u.id}`, {
                                status: u.status === "active" ? "disabled" : "active",
                              });
                              await loadAll();
                              toast.success("用户状态已更新");
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : "操作失败");
                            }
                          }}
                        >
                          {u.status === "active" ? "停用" : "启用"}
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>
    </div>
  );
}
