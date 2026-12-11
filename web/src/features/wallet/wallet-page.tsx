import { useEffect, useState } from "react";
import { Gift } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle, Badge } from "@/components/ui/card";
import { http } from "@/lib/api";
import { formatCredits, formatTime } from "@/lib/utils";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

type LedgerItem = {
  id: string;
  deltaMicrocredits: number;
  balanceAfter: number;
  kind: string;
  summary: string;
  createdAt: string;
};

export function WalletPage() {
  const billing = useGlobalConfigStore((s) => s.config.billing);
  const pageSize = useGlobalConfigStore((s) => s.config.defaults.pagination.default);
  const bootstrap = useGlobalConfigStore((s) => s.bootstrap);

  const [account, setAccount] = useState<{ balanceMicrocredits: number; frozenMicrocredits: number; availableMicrocredits: number } | null>(null);
  const [ledger, setLedger] = useState<LedgerItem[]>([]);
  const [checkingIn, setCheckingIn] = useState(false);

  const load = async () => {
    try {
      const res = await http.get<{ account: typeof account; ledger: LedgerItem[] }>(`/api/v1/wallet?pageSize=${pageSize}`);
      setAccount(res.account);
      setLedger(res.ledger || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "加载钱包失败");
    }
  };

  useEffect(() => {
    void load();
  }, [pageSize]);

  const handleCheckin = async () => {
    setCheckingIn(true);
    try {
      const res = await http.post<{ bonusMicrocredits: number }>("/api/v1/wallet/checkin");
      toast.success(`签到成功，获得 +${formatCredits(res.bonusMicrocredits, billing.creditScale)} 积分`);
      await Promise.all([load(), bootstrap(true)]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "签到失败");
    } finally {
      setCheckingIn(false);
    }
  };

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">积分钱包</h1>
          <p className="text-sm text-muted-foreground">
            计价币种：{billing.currency} · 积分精度由全局配置中心统一控制（1 积分 = {billing.creditScale.toLocaleString()} 微积分）
          </p>
        </div>
        {billing.checkinBonusMicrocredits > 0 && (
          <Button onClick={handleCheckin} disabled={checkingIn}>
            <Gift className="h-4 w-4" />
            每日签到 (+{formatCredits(billing.checkinBonusMicrocredits, billing.creditScale)})
          </Button>
        )}
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader>
            <CardDescription>可用积分</CardDescription>
            <CardTitle className="text-2xl">{formatCredits(account?.availableMicrocredits, billing.creditScale)}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>总余额</CardDescription>
            <CardTitle className="text-2xl">{formatCredits(account?.balanceMicrocredits, billing.creditScale)}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>任务预扣冻结中</CardDescription>
            <CardTitle className="text-2xl">{formatCredits(account?.frozenMicrocredits, billing.creditScale)}</CardTitle>
          </CardHeader>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>账本流水</CardTitle>
        </CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="border-b border-border bg-muted/50 text-left">
              <tr>
                <th className="px-4 py-3 font-medium text-muted-foreground">类型</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">变动</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">变动后余额</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">说明</th>
                <th className="px-4 py-3 font-medium text-muted-foreground">时间</th>
              </tr>
            </thead>
            <tbody>
              {ledger.map((item) => (
                <tr key={item.id} className="border-b border-border last:border-0">
                  <td className="px-4 py-3">
                    <Badge variant="outline">{item.kind}</Badge>
                  </td>
                  <td className={`px-4 py-3 font-semibold ${item.deltaMicrocredits >= 0 ? "text-emerald-600" : "text-red-500"}`}>
                    {item.deltaMicrocredits >= 0 ? "+" : ""}
                    {formatCredits(item.deltaMicrocredits, billing.creditScale)}
                  </td>
                  <td className="px-4 py-3">{formatCredits(item.balanceAfter, billing.creditScale)}</td>
                  <td className="px-4 py-3 text-muted-foreground">{item.summary}</td>
                  <td className="px-4 py-3 text-xs text-muted-foreground">{formatTime(item.createdAt)}</td>
                </tr>
              ))}
              {ledger.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-8 text-center text-muted-foreground">
                    暂无账本流水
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
