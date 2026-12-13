import { useState } from "react";
import { useOutletContext } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, ChevronDown, Coins, Loader2, Lock, Vault } from "lucide-react";
import { PageHeader, PaginationBar, TableSurface, WorkspacePage } from "@/components/layout/workspace-page";
import {
    ShadcnAlert,
    ShadcnButton,
    ShadcnDialog,
    ShadcnDialogContent,
    ShadcnDialogTitle,
    ShadcnDropdownMenu,
    ShadcnDropdownMenuContent,
    ShadcnDropdownMenuItem,
    ShadcnDropdownMenuTrigger,
    ShadcnInput,
    ShadcnLabel,
    useShadcnFeedback,
} from "@/components/ui/shadcn";
import { parseTeamCreditAmount, teamCredits, teamKeys } from "@/lib/team-query-keys";
import { getTeamLedger, getTeamWallet, listTeamMembers, transferTeamCredits, type TeamLedgerEntry, type TeamSummary } from "@/services/api/teams";
import { useUserStore } from "@/stores/use-user-store";

const actions = { fund: "转入团队", withdraw: "转回个人", allocate: "划拨额度", reclaim: "回收额度" };
type TransferAction = keyof typeof actions;
const transferDescriptions: Record<string, string> = { ...actions, group_fund: "公司划入小组", group_withdraw: "小组退回公司", member_leave: "离队回收", billing_release: "离队后退回余额" };
const billingDescriptions = { reserve: "任务冻结", consume: "任务结算", refund: "任务退回" };

export function TeamWalletPane() {
    const team = useOutletContext<TeamSummary>();
    const userId = useUserStore((state) => state.user?.id) || "";
    const prefix = teamKeys.space(userId, team.id);
    const owner = team.role === "owner";
    const captions = team.parentId ? { ...actions, fund: "从公司公共池转入", withdraw: "转回公司公共池" } : { ...actions, fund: "从个人钱包转入" };
    const { message } = useShadcnFeedback();
    const queryClient = useQueryClient();
    const wallet = useQuery({ queryKey: [...prefix, "wallet"], queryFn: ({ signal }) => getTeamWallet(team.id, signal) });
    const members = useQuery({ queryKey: [...prefix, "members"], queryFn: ({ signal }) => listTeamMembers(team.id, signal), enabled: owner });
    const [{ page, pageSize }, setPagination] = useState({ page: 1, pageSize: 20 });
    const ledger = useQuery({
        queryKey: [...prefix, "ledger", page, pageSize],
        queryFn: ({ signal }) => getTeamLedger(team.id, page, pageSize, signal),
        placeholderData: keepPreviousData,
    });
    const [form, setForm] = useState<{ action: TransferAction; membershipId?: string; idempotencyKey: string }>();
    const [amount, setAmount] = useState("");
    const openTransfer = (action: TransferAction, membershipId?: string) => {
        setAmount("");
        setForm({ action, membershipId, idempotencyKey: crypto.randomUUID() });
    };
    const parsedAmount = parseTeamCreditAmount(amount);
    const transfer = useMutation({
        mutationFn: async () => {
            if (!form || parsedAmount === undefined) throw new Error("请输入大于零且最多六位小数的积分");
            if ((form.action === "allocate" || form.action === "reclaim") && !form.membershipId) throw new Error("请选择团队成员");
            return transferTeamCredits(team.id, { ...form, amountMicrocredits: parsedAmount });
        },
        onSuccess: async () => {
            setForm(undefined);
            await queryClient.invalidateQueries({ queryKey: prefix });
            if (team.parentId) await queryClient.invalidateQueries({ queryKey: teamKeys.space(userId, team.parentId) });
            window.dispatchEvent(new CustomEvent("wallet:updated"));
            message.success("积分划转成功");
        },
        onError: (error) => message.error(error.message),
    });
    const account = wallet.data?.myAccount;
    const ledgerAccount = (entry: TeamLedgerEntry) => {
        if (entry.accountId === account?.id) return "我的团队额度";
        if (entry.accountId === wallet.data?.pool?.id) return "团队待分配";
        if (entry.membershipId) {
            const member = members.data?.find((candidate) => candidate.id === entry.membershipId);
            return member?.displayName || member?.username || "历史成员额度";
        }
        return "所有者个人钱包";
    };
    const selectedMember = members.data?.find((member) => member.id === form?.membershipId);

    const content = (
        <div className="team-pane team-wallet-pane space-y-5">
            <div className="studio-band team-pane-band">
                <PageHeader
                    title={owner ? "团队积分" : "我的团队额度"}
                    description="公共池中的积分由所有者划拨。分给你的额度只能在当前空间消费。"
                    actions={
                        owner ? (
                            <>
                                <ShadcnButton variant="outline" size="sm" onClick={() => openTransfer("withdraw")}>
                                    {captions.withdraw}
                                </ShadcnButton>
                                <ShadcnButton variant="primary" size="sm" onClick={() => openTransfer("fund")}>
                                    {captions.fund}
                                </ShadcnButton>
                            </>
                        ) : (
                            <ShadcnButton variant="outline" size="sm" onClick={() => void wallet.refetch()}>
                                刷新额度
                            </ShadcnButton>
                        )
                    }
                />
            </div>
            {wallet.isError ? (
                <ShadcnAlert
                    tone="error"
                    title="额度读取失败"
                    description={wallet.error.message}
                    action={
                        <ShadcnButton variant="outline" size="xs" onClick={() => void wallet.refetch()}>
                            重试
                        </ShadcnButton>
                    }
                />
            ) : null}
            <div className="team-wallet-stats">
                {[
                    { label: "我的可用额度", value: account?.availableMicrocredits, icon: Coins },
                    { label: "公共待分配", value: wallet.data?.poolAvailableMicrocredits, icon: Vault },
                    { label: "我的任务冻结", value: account?.reservedMicrocredits, icon: Lock },
                ].map((stat) => {
                    const Icon = stat.icon;
                    return (
                        <div key={stat.label} className="team-stat-card">
                            <div className="team-stat-label">
                                <span>{stat.label}</span>
                                <Icon aria-hidden />
                            </div>
                            <strong className="team-stat-value">
                                {stat.value === undefined ? "—" : teamCredits(stat.value)}
                                <span>积分</span>
                            </strong>
                        </div>
                    );
                })}
            </div>
            {owner ? (
                <section className="space-y-3">
                    <h2 className="font-semibold">成员额度</h2>
                    {members.isError ? <ShadcnAlert tone="error" title={members.error.message} /> : null}
                    <TableSurface>
                        <div className="overflow-x-auto">
                            <table className="w-full min-w-[600px] border-collapse text-left text-sm">
                                <thead>
                                    <tr className="border-b border-[var(--user-border)] text-xs text-[var(--user-ink-soft)]">
                                        <th className="px-4 py-3 font-medium">成员</th>
                                        <th className="px-4 py-3 font-medium">可用</th>
                                        <th className="px-4 py-3 font-medium">冻结</th>
                                        <th className="px-4 py-3 font-medium">操作</th>
                                    </tr>
                                </thead>
                                <tbody className="divide-y divide-[var(--user-border)]">
                                    {wallet.isPending || members.isPending ? (
                                        <tr>
                                            <td colSpan={4} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                                正在加载成员额度…
                                            </td>
                                        </tr>
                                    ) : !wallet.data?.members?.length ? (
                                        <tr>
                                            <td colSpan={4} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                                暂无成员额度记录
                                            </td>
                                        </tr>
                                    ) : (
                                        wallet.data.members.map((entry) => {
                                            const member = members.data?.find((item) => item.id === entry.membershipId);
                                            return (
                                                <tr key={entry.membershipId} data-row-key={entry.membershipId} className="transition-colors hover:bg-white/[0.02]">
                                                    <td className="px-4 py-3 font-medium">{member?.displayName || member?.username || entry.userId}</td>
                                                    <td className="px-4 py-3 tabular-nums">{teamCredits(entry.account.availableMicrocredits)}</td>
                                                    <td className="px-4 py-3 tabular-nums">{teamCredits(entry.account.reservedMicrocredits)}</td>
                                                    <td className="px-4 py-3">
                                                        <div className="flex gap-2">
                                                            <ShadcnButton variant="outline" size="xs" onClick={() => openTransfer("allocate", entry.membershipId)}>
                                                                划拨
                                                            </ShadcnButton>
                                                            <ShadcnButton variant="outline" size="xs" onClick={() => openTransfer("reclaim", entry.membershipId)}>
                                                                回收
                                                            </ShadcnButton>
                                                        </div>
                                                    </td>
                                                </tr>
                                            );
                                        })
                                    )}
                                </tbody>
                            </table>
                        </div>
                    </TableSurface>
                </section>
            ) : null}
            <section className="space-y-3">
                <h2 className="font-semibold">{owner ? "团队资金流水" : "我的团队流水"}</h2>
                {ledger.isError ? <ShadcnAlert tone="error" title={ledger.error.message} /> : null}
                <TableSurface>
                    <div className="overflow-x-auto">
                        <table className="w-full min-w-[650px] border-collapse text-left text-sm">
                            <thead>
                                <tr className="border-b border-[var(--user-border)] text-xs text-[var(--user-ink-soft)]">
                                    <th className="px-4 py-3 font-medium">时间</th>
                                    <th className="px-4 py-3 font-medium">账户</th>
                                    <th className="px-4 py-3 font-medium">说明</th>
                                    <th className="px-4 py-3 font-medium">可用变动</th>
                                    <th className="px-4 py-3 font-medium">冻结变动</th>
                                    <th className="px-4 py-3 font-medium">变动后可用</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-[var(--user-border)]">
                                {ledger.isPending ? (
                                    <tr>
                                        <td colSpan={6} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                            正在加载流水…
                                        </td>
                                    </tr>
                                ) : !ledger.data?.entries?.length ? (
                                    <tr>
                                        <td colSpan={6} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                            暂无流水记录
                                        </td>
                                    </tr>
                                ) : (
                                    ledger.data.entries.map((entry) => (
                                        <tr key={entry.id} data-row-key={entry.id} className="transition-colors hover:bg-white/[0.02]">
                                            <td className="px-4 py-3 text-xs text-[var(--user-ink-muted)]">{new Date(entry.createdAt).toLocaleString()}</td>
                                            <td className="px-4 py-3">{ledgerAccount(entry)}</td>
                                            <td className="px-4 py-3">{entry.type === "team_transfer" ? transferDescriptions[entry.note || ""] || "团队划转" : billingDescriptions[entry.type]}</td>
                                            <td className="px-4 py-3 tabular-nums">{teamCredits(entry.availableDeltaMicrocredits)}</td>
                                            <td className="px-4 py-3 tabular-nums">{teamCredits(entry.reservedDeltaMicrocredits)}</td>
                                            <td className="px-4 py-3 tabular-nums">{teamCredits(entry.availableAfterMicrocredits)}</td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                </TableSurface>
                <PaginationBar
                    current={page}
                    pageSize={pageSize}
                    total={ledger.data?.total ?? 0}
                    pageSizeOptions={[10, 20, 50, 100]}
                    onChange={(nextPage, nextPageSize) => setPagination({ page: nextPageSize === pageSize ? nextPage : 1, pageSize: nextPageSize })}
                />
            </section>
            <ShadcnDialog
                open={Boolean(form)}
                onOpenChange={(nextOpen) => {
                    if (!nextOpen && !transfer.isPending) setForm(undefined);
                }}
            >
                <ShadcnDialogContent className="max-w-md">
                    <ShadcnDialogTitle className="text-base font-semibold">{form ? captions[form.action] : "积分划转"}</ShadcnDialogTitle>
                    <form
                        className="mt-4 space-y-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            if (parsedAmount !== undefined && !transfer.isPending) transfer.mutate();
                        }}
                    >
                        {form?.action === "allocate" || form?.action === "reclaim" ? (
                            <div className="space-y-1.5">
                                <ShadcnLabel>团队成员</ShadcnLabel>
                                <ShadcnDropdownMenu>
                                    <ShadcnDropdownMenuTrigger asChild disabled={transfer.isPending}>
                                        <button
                                            type="button"
                                            disabled={transfer.isPending}
                                            className="flex h-10 w-full items-center justify-between gap-2 rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-3 text-sm text-[var(--user-ink)] transition hover:border-[var(--jm-border-strong)] disabled:opacity-50 cursor-pointer"
                                        >
                                            <span className="truncate">{selectedMember ? `${selectedMember.displayName || selectedMember.username} (@${selectedMember.username})` : "请选择团队成员"}</span>
                                            <ChevronDown className="size-4 shrink-0 text-[var(--user-ink-muted)]" />
                                        </button>
                                    </ShadcnDropdownMenuTrigger>
                                    <ShadcnDropdownMenuContent align="start" className="max-h-64 w-[360px] overflow-y-auto">
                                        {(members.data ?? []).map((member) => (
                                            <ShadcnDropdownMenuItem key={member.id} onSelect={() => setForm({ ...form, membershipId: member.id, idempotencyKey: crypto.randomUUID() })}>
                                                <span className="flex-1 truncate">{`${member.displayName || member.username} (@${member.username})`}</span>
                                                {member.id === form.membershipId ? <Check className="size-3.5 text-[var(--jm-accent)]" /> : null}
                                            </ShadcnDropdownMenuItem>
                                        ))}
                                    </ShadcnDropdownMenuContent>
                                </ShadcnDropdownMenu>
                            </div>
                        ) : null}
                        <div className="space-y-1.5">
                            <ShadcnLabel htmlFor="team-transfer-amount">积分数量</ShadcnLabel>
                            <div className="relative">
                                <ShadcnInput
                                    id="team-transfer-amount"
                                    value={amount}
                                    disabled={transfer.isPending}
                                    inputMode="decimal"
                                    placeholder="例如 100"
                                    className="pr-12"
                                    onChange={(event) => {
                                        setAmount(event.target.value);
                                        if (form) setForm({ ...form, idempotencyKey: crypto.randomUUID() });
                                    }}
                                />
                                <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-[var(--user-ink-soft)]">积分</span>
                            </div>
                        </div>
                        <p className="text-xs text-[var(--user-ink-muted)]">
                            {form?.action === "fund"
                                ? team.parentId
                                    ? `从「${team.parentName}」的公共池划入当前小组。分配给成员后即可使用。`
                                    : "从你的个人可用余额转入公司公共池。分配给成员后即可使用。"
                                : form?.action === "withdraw"
                                  ? team.parentId
                                      ? `小组尚未分配的积分将退回「${team.parentName}」的公共池。`
                                      : "将公司尚未分配的积分转回你的个人钱包。"
                                  : form?.action === "allocate"
                                    ? "从团队待分配余额划拨给所选成员，成员个人钱包不会增加。"
                                    : "只回收所选成员尚未使用的可用额度，任务冻结额度保持不变。"}
                        </p>
                        <div className="flex items-center justify-end gap-2 pt-2">
                            <ShadcnButton type="button" variant="outline" size="sm" disabled={transfer.isPending} onClick={() => setForm(undefined)}>
                                取消
                            </ShadcnButton>
                            <ShadcnButton type="submit" variant="primary" size="sm" disabled={parsedAmount === undefined || transfer.isPending}>
                                {transfer.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
                                确认划转
                            </ShadcnButton>
                        </div>
                    </form>
                </ShadcnDialogContent>
            </ShadcnDialog>
        </div>
    );
    return <WorkspacePage>{content}</WorkspacePage>;
}
