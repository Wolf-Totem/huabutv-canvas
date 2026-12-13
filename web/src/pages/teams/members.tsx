import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Search, UserPlus } from "lucide-react";
import { useNavigate, useOutletContext } from "react-router";
import { PageHeader, PaginationBar, TableSurface } from "@/components/layout/workspace-page";
import { ShadcnAlert, ShadcnBadge, ShadcnButton, ShadcnDialog, ShadcnDialogContent, ShadcnDialogTitle, ShadcnInput, useShadcnFeedback } from "@/components/ui/shadcn";
import { teamKeys } from "@/lib/team-query-keys";
import { inviteTeamUser, leaveTeam, listTeamInvitations, listTeamMembers, removeTeamMember, revokeTeamInvitation, searchTeamInviteCandidates, type TeamSummary } from "@/services/api/teams";
import { useUserStore } from "@/stores/use-user-store";

const invitationLabels = { pending: "等待接受", accepted: "已接受", rejected: "已拒绝", revoked: "已撤回", expired: "已过期" };
const INVITATION_PAGE_SIZE = 10;

export function TeamMembersPane() {
    const team = useOutletContext<TeamSummary>();
    const userId = useUserStore((state) => state.user?.id) || "";
    const owner = team.role === "owner";
    const queryClient = useQueryClient();
    const navigate = useNavigate();
    const { message, confirm } = useShadcnFeedback();
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState("");
    const [query, setQuery] = useState("");
    const [invitationPage, setInvitationPage] = useState(1);
    useEffect(() => {
        const timer = setTimeout(() => setQuery(search.trim()), 250);
        return () => clearTimeout(timer);
    }, [search]);
    const prefix = teamKeys.space(userId, team.id);
    const members = useQuery({ queryKey: [...prefix, "members"], queryFn: ({ signal }) => listTeamMembers(team.id, signal) });
    const invitations = useQuery({ queryKey: [...prefix, "invitations"], queryFn: ({ signal }) => listTeamInvitations(team.id, signal), enabled: owner });
    const candidates = useQuery({ queryKey: [...prefix, "candidates", query], queryFn: ({ signal }) => searchTeamInviteCandidates(team.id, query, signal), enabled: owner && open && Boolean(query) });
    const action = useMutation({
        mutationFn: async (input: { kind: "invite" | "revoke" | "remove" | "leave"; id?: string }) => {
            if (input.kind === "invite") return inviteTeamUser(team.id, input.id!);
            if (input.kind === "revoke") return revokeTeamInvitation(team.id, input.id!);
            if (input.kind === "remove") return removeTeamMember(team.id, input.id!);
            return leaveTeam(team.id);
        },
        onSuccess: async (_, input) => {
            if (input.kind === "leave") {
                queryClient.removeQueries({ queryKey: prefix });
                navigate("/teams");
            }
            await queryClient.invalidateQueries({ queryKey: teamKeys.all(userId) });
            message.success(input.kind === "invite" ? "邀请已发送" : "操作成功");
        },
        onError: (error) => message.error(error.message),
    });

    const invitationRows = invitations.data ?? [];
    const pagedInvitations = invitationRows.slice((invitationPage - 1) * INVITATION_PAGE_SIZE, invitationPage * INVITATION_PAGE_SIZE);

    return (
        <div className="team-pane space-y-5">
            <div className="studio-band team-pane-band">
                <PageHeader
                    title="成员与邀请"
                    description="成员共享团队内容，个人账号与个人积分保持独立。"
                    actions={
                        owner ? (
                            <ShadcnButton variant="primary" size="sm" onClick={() => setOpen(true)}>
                                <UserPlus className="size-4" />
                                邀请成员
                            </ShadcnButton>
                        ) : (
                            <ShadcnButton
                                variant="destructive"
                                size="sm"
                                disabled={action.isPending}
                                onClick={() =>
                                    confirm({
                                        title: "退出当前空间？",
                                        content: team.parentId ? "小组会收回你的可用额度，你仍是公司成员。" : "同时退出该公司下的所有小组，各空间分别收回你的可用额度。",
                                        danger: true,
                                        okText: "确认退出",
                                        onOk: async () => {
                                            await action.mutateAsync({ kind: "leave" });
                                        },
                                    })
                                }
                            >
                                {action.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
                                退出团队
                            </ShadcnButton>
                        )
                    }
                />
            </div>
            {members.isError ? (
                <ShadcnAlert
                    tone="error"
                    title="成员读取失败"
                    description={members.error.message}
                    action={
                        <ShadcnButton variant="outline" size="xs" onClick={() => void members.refetch()}>
                            重试
                        </ShadcnButton>
                    }
                />
            ) : null}
            <TableSurface>
                <div className="overflow-x-auto">
                    <table className="w-full min-w-[550px] border-collapse text-left text-sm">
                        <thead>
                            <tr className="border-b border-[var(--user-border)] text-xs text-[var(--user-ink-soft)]">
                                <th className="px-4 py-3 font-medium">成员</th>
                                <th className="px-4 py-3 font-medium">角色</th>
                                <th className="px-4 py-3 font-medium">操作</th>
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-[var(--user-border)]">
                            {members.isPending ? (
                                <tr>
                                    <td colSpan={3} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                        正在加载成员列表…
                                    </td>
                                </tr>
                            ) : !members.data?.length ? (
                                <tr>
                                    <td colSpan={3} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                        暂无成员
                                    </td>
                                </tr>
                            ) : (
                                members.data.map((member) => (
                                    <tr key={member.id} className="transition-colors hover:bg-white/[0.02]">
                                        <td className="px-4 py-3">
                                            <strong className="font-medium text-[var(--user-ink)]">{member.displayName || member.username}</strong>
                                            <div className="text-xs text-[var(--user-ink-soft)]">@{member.username}</div>
                                        </td>
                                        <td className="px-4 py-3">
                                            <ShadcnBadge variant={member.role === "owner" ? "accent" : "default"}>{member.role === "owner" ? "所有者" : "成员"}</ShadcnBadge>
                                        </td>
                                        <td className="px-4 py-3">
                                            {owner && member.role !== "owner" ? (
                                                <ShadcnButton
                                                    variant="destructive"
                                                    size="xs"
                                                    disabled={action.isPending}
                                                    onClick={() =>
                                                        confirm({
                                                            title: `移除 ${member.displayName || member.username}？`,
                                                            content: team.parentId ? "可用额度退回小组，已有小组素材保留。" : "同时移出该公司下的所有小组，每个空间分别回收该成员的可用额度。",
                                                            danger: true,
                                                            okText: "确认移除",
                                                            onOk: async () => {
                                                                await action.mutateAsync({ kind: "remove", id: member.id });
                                                            },
                                                        })
                                                    }
                                                >
                                                    移除
                                                </ShadcnButton>
                                            ) : (
                                                <span className="text-[var(--user-ink-soft)]">—</span>
                                            )}
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </TableSurface>
            {owner ? (
                <section className="space-y-3">
                    <h2 className="font-semibold">邀请记录</h2>
                    {invitations.isError ? <ShadcnAlert tone="error" title={invitations.error.message} /> : null}
                    <TableSurface>
                        <div className="overflow-x-auto">
                            <table className="w-full min-w-[550px] border-collapse text-left text-sm">
                                <thead>
                                    <tr className="border-b border-[var(--user-border)] text-xs text-[var(--user-ink-soft)]">
                                        <th className="px-4 py-3 font-medium">被邀请人</th>
                                        <th className="px-4 py-3 font-medium">状态</th>
                                        <th className="px-4 py-3 font-medium">有效期</th>
                                        <th className="px-4 py-3 font-medium">操作</th>
                                    </tr>
                                </thead>
                                <tbody className="divide-y divide-[var(--user-border)]">
                                    {invitations.isPending ? (
                                        <tr>
                                            <td colSpan={4} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                                正在加载邀请记录…
                                            </td>
                                        </tr>
                                    ) : !pagedInvitations.length ? (
                                        <tr>
                                            <td colSpan={4} className="px-4 py-8 text-center text-xs text-[var(--user-ink-muted)]">
                                                暂无邀请记录
                                            </td>
                                        </tr>
                                    ) : (
                                        pagedInvitations.map((invitation) => (
                                            <tr key={invitation.id} className="transition-colors hover:bg-white/[0.02]">
                                                <td className="px-4 py-3 font-medium text-[var(--user-ink)]">{invitation.inviteeName}</td>
                                                <td className="px-4 py-3">
                                                    <ShadcnBadge>{invitationLabels[invitation.status as keyof typeof invitationLabels] ?? invitation.status}</ShadcnBadge>
                                                </td>
                                                <td className="px-4 py-3 text-xs text-[var(--user-ink-muted)]">{new Date(invitation.expiresAt).toLocaleString()}</td>
                                                <td className="px-4 py-3">
                                                    {invitation.status === "pending" ? (
                                                        <ShadcnButton variant="outline" size="xs" disabled={action.isPending} onClick={() => action.mutate({ kind: "revoke", id: invitation.id })}>
                                                            撤回
                                                        </ShadcnButton>
                                                    ) : null}
                                                </td>
                                            </tr>
                                        ))
                                    )}
                                </tbody>
                            </table>
                        </div>
                    </TableSurface>
                    {invitationRows.length > INVITATION_PAGE_SIZE ? <PaginationBar current={invitationPage} pageSize={INVITATION_PAGE_SIZE} total={invitationRows.length} onChange={(nextPage) => setInvitationPage(nextPage)} /> : null}
                </section>
            ) : null}
            <ShadcnDialog open={open} onOpenChange={setOpen}>
                <ShadcnDialogContent className="max-w-md">
                    <ShadcnDialogTitle className="text-base font-semibold">{team.parentId ? "邀请公司成员加入小组" : "邀请平台用户"}</ShadcnDialogTitle>
                    <div className="mt-4 space-y-4">
                        <div className="relative">
                            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-[var(--user-ink-soft)]" />
                            <ShadcnInput value={search} onChange={(event) => setSearch(event.target.value)} placeholder="输入账号或名称" aria-label="查找平台用户" className="pl-9" />
                        </div>
                        <p className="text-xs text-[var(--user-ink-muted)]">{team.parentId ? `可邀请已加入「${team.parentName}」的成员。` : "对方接受后才会加入团队。"}同名用户请核对账号。</p>
                        {candidates.isError ? <ShadcnAlert tone="error" title={candidates.error.message} /> : null}
                        {query && candidates.isFetching ? (
                            <p role="status" className="text-xs text-[var(--user-ink-muted)]">
                                正在搜索…
                            </p>
                        ) : null}
                        {query && candidates.data?.length === 0 ? <p className="text-xs text-[var(--user-ink-muted)]">未找到可匹配的用户</p> : null}
                        <div className="max-h-72 space-y-2 overflow-y-auto">
                            {candidates.data?.map((candidate) => (
                                <div key={candidate.id} className="flex items-center justify-between gap-3 rounded-xl border border-[var(--user-border)] p-3">
                                    <div>
                                        <strong className="text-sm font-medium">{candidate.displayName || candidate.username}</strong>
                                        <p className="text-xs text-[var(--user-ink-soft)]">@{candidate.username}</p>
                                    </div>
                                    <ShadcnButton variant="outline" size="xs" disabled={candidate.status !== "available" || action.isPending} onClick={() => action.mutate({ kind: "invite", id: candidate.id })}>
                                        {candidate.status === "member" ? "已加入" : candidate.status === "pending" ? "待接受" : "邀请"}
                                    </ShadcnButton>
                                </div>
                            ))}
                        </div>
                    </div>
                </ShadcnDialogContent>
            </ShadcnDialog>
        </div>
    );
}
