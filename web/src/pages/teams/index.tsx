import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Building2, Check, ChevronDown, Loader2, Plus, UserPlus, Users } from "lucide-react";
import { Link, Outlet, useNavigate, useParams, useSearchParams } from "react-router";
import { WorkspacePage, PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import "./teams.css";
import { openTeamInvitations } from "@/components/layout/team-invitation-center";
import {
    ShadcnAlert,
    ShadcnBadge,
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
import { teamKeys } from "@/lib/team-query-keys";
import { createTeam, createTeamGroup, getTeam, listTeams } from "@/services/api/teams";
import { ApiError } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";

export function TeamQueryError({ error, retry }: { error: Error; retry: () => unknown }) {
    return (
        <ShadcnAlert
            tone="error"
            title="读取失败"
            description={error.message}
            action={
                <ShadcnButton variant="outline" size="xs" onClick={() => void retry()}>
                    重试
                </ShadcnButton>
            }
        />
    );
}

export default function TeamsPage() {
    const userId = useUserStore((state) => state.user?.id) || "";
    const teams = useQuery({ queryKey: teamKeys.list(userId), queryFn: ({ signal }) => listTeams(signal) });
    const queryClient = useQueryClient();
    const navigate = useNavigate();
    const { message } = useShadcnFeedback();
    const [params, setParams] = useSearchParams();
    const creating = params.has("create");
    const parentId = params.get("parent") || "";
    const roots = teams.data?.filter((team) => !team.parentId) || [];
    const owned = roots.filter((team) => team.role === "owner");
    const canCreateHere = !parentId || owned.some((team) => team.id === parentId);
    const [name, setName] = useState("");
    const openCreate = (parent?: string) => {
        setName("");
        setParams(parent ? { create: "1", parent } : { create: "1" });
    };
    const create = useMutation({
        mutationFn: () => (parentId ? createTeamGroup(parentId, name.trim()) : createTeam(name.trim())),
        onSuccess: async (team) => {
            await queryClient.invalidateQueries({ queryKey: teamKeys.all(userId) });
            navigate(`/teams/${encodeURIComponent(team.id)}`, { replace: true });
        },
        onError: (error) => message.error(error.message),
    });
    const parentOptions = [{ value: "", label: "无上级 · 新建公司或独立团队" }, ...owned.map((company) => ({ value: company.id, label: company.name }))];
    const currentParentLabel = parentOptions.find((item) => item.value === parentId)?.label ?? "无上级 · 新建公司或独立团队";

    return (
        <WorkspacePage className="studio-collection-page teams-page">
            <div className="studio-band teams-studio-band">
                <PageHeader
                    title="公司与团队"
                    description="进入已加入的公司和小组，管理成员与共享素材。"
                    meta={<span className="app-projects-header-meta">{roots.length} 个空间</span>}
                    actions={
                        <>
                            <ShadcnButton variant="outline" size="sm" onClick={openTeamInvitations}>
                                <UserPlus className="size-4" />
                                团队邀请
                            </ShadcnButton>
                            <ShadcnButton variant="primary" size="sm" onClick={() => openCreate()}>
                                <Plus className="size-4" />
                                创建空间
                            </ShadcnButton>
                        </>
                    }
                />
            </div>
            <div className="mt-6">
                {teams.isError ? <TeamQueryError error={teams.error} retry={teams.refetch} /> : null}
                {teams.isPending ? <WorkspaceLoadingState label="正在读取团队" detail="正在同步你的公司与小组空间。" rows={2} /> : null}
                {teams.data?.length === 0 ? (
                    <WorkspaceState
                        icon="projects"
                        title="还没有加入团队"
                        description="创建自己的团队，或在「团队邀请」中接受他人的邀请。"
                        action={
                            <ShadcnButton variant="primary" size="sm" onClick={() => openCreate()}>
                                <Plus className="size-4" />
                                创建空间
                            </ShadcnButton>
                        }
                    />
                ) : null}
                <div className="grid items-start gap-4 md:grid-cols-2">
                    {!teams.isError &&
                        roots.map((team) => (
                            <section key={team.id} className="team-space-card">
                                <Link to={`/teams/${encodeURIComponent(team.id)}`} className="team-space-head">
                                    <span className="space-directory-icon">
                                        <Building2 aria-hidden />
                                    </span>
                                    <h2 className="min-w-0 flex-1 truncate font-semibold">{team.name}</h2>
                                    <ShadcnBadge className={team.role === "owner" ? "team-role-pill is-owner" : "team-role-pill"}>{team.role === "owner" ? "所有者" : "成员"}</ShadcnBadge>
                                    <ArrowRight className="team-space-arrow size-4" aria-hidden />
                                </Link>
                                <ul className="team-group-list">
                                    {teams.data
                                        ?.filter((group) => group.parentId === team.id)
                                        .map((group) => (
                                            <li key={group.id}>
                                                <Link className="team-group-link" to={`/teams/${encodeURIComponent(group.id)}`}>
                                                    <Users className="team-group-icon size-4 shrink-0" aria-hidden />
                                                    <span className="truncate">{group.name}</span>
                                                    <ArrowRight className="team-group-arrow size-3.5" aria-hidden />
                                                </Link>
                                            </li>
                                        ))}
                                </ul>
                                {team.role === "owner" ? (
                                    <ShadcnButton variant="ghost" size="xs" className="team-create-group" onClick={() => openCreate(team.id)}>
                                        <Plus className="size-3.5" />
                                        创建小组
                                    </ShadcnButton>
                                ) : null}
                            </section>
                        ))}
                </div>
            </div>
            <ShadcnDialog
                open={creating}
                onOpenChange={(nextOpen) => {
                    if (!nextOpen && !create.isPending) setParams({}, { replace: true });
                }}
            >
                <ShadcnDialogContent className="max-w-md">
                    <ShadcnDialogTitle className="text-base font-semibold">{parentId ? "创建小组" : "创建空间"}</ShadcnDialogTitle>
                    <form
                        className="mt-4 space-y-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            if (name.trim() && canCreateHere && !create.isPending) create.mutate();
                        }}
                    >
                        <div className="space-y-1.5">
                            <ShadcnLabel>所属空间</ShadcnLabel>
                            <ShadcnDropdownMenu>
                                <ShadcnDropdownMenuTrigger asChild disabled={create.isPending}>
                                    <button
                                        type="button"
                                        aria-label="所属空间"
                                        disabled={create.isPending}
                                        className="flex h-10 w-full items-center justify-between gap-2 rounded-xl border border-[var(--jm-border)] bg-[var(--jm-surface-elevated)] px-3 text-sm text-[var(--user-ink)] transition hover:border-[var(--jm-border-strong)] disabled:opacity-50 cursor-pointer"
                                    >
                                        <span className="truncate">{currentParentLabel}</span>
                                        <ChevronDown className="size-4 shrink-0 text-[var(--user-ink-muted)]" />
                                    </button>
                                </ShadcnDropdownMenuTrigger>
                                <ShadcnDropdownMenuContent align="start" className="max-h-64 w-[360px] overflow-y-auto">
                                    {parentOptions.map((option) => (
                                        <ShadcnDropdownMenuItem key={option.value || "__root"} onSelect={() => setParams(option.value ? { create: "1", parent: option.value } : { create: "1" }, { replace: true })}>
                                            <span className="flex-1 truncate">{option.label}</span>
                                            {option.value === parentId ? <Check className="size-3.5 text-[var(--jm-accent)]" /> : null}
                                        </ShadcnDropdownMenuItem>
                                    ))}
                                </ShadcnDropdownMenuContent>
                            </ShadcnDropdownMenu>
                        </div>
                        <div className="space-y-1.5">
                            <ShadcnLabel htmlFor="team-create-name">{parentId ? "小组名称" : "公司或团队名称"}</ShadcnLabel>
                            <ShadcnInput id="team-create-name" value={name} onChange={(event) => setName(event.target.value)} maxLength={80} disabled={create.isPending} placeholder={parentId ? "例如：剪辑组" : "例如：星河工作室"} />
                        </div>
                        <p className="text-xs text-[var(--user-ink-muted)]">{parentId ? "从所属公司邀请成员加入小组。小组有独立的额度和素材库。" : "创建后可邀请平台用户加入，也可在公司下建立多个小组。"}</p>
                        <div className="flex items-center justify-end gap-2 pt-2">
                            <ShadcnButton type="button" variant="outline" size="sm" disabled={create.isPending} onClick={() => setParams({}, { replace: true })}>
                                取消
                            </ShadcnButton>
                            <ShadcnButton type="submit" variant="primary" size="sm" disabled={!name.trim() || !canCreateHere || create.isPending}>
                                {create.isPending ? <Loader2 className="size-3.5 animate-spin" /> : null}
                                创建
                            </ShadcnButton>
                        </div>
                    </form>
                </ShadcnDialogContent>
            </ShadcnDialog>
        </WorkspacePage>
    );
}

export function TeamWorkspacePage() {
    const { teamId = "" } = useParams();
    const userId = useUserStore((state) => state.user?.id) || "";
    const queryClient = useQueryClient();
    const teamQuery = useQuery({
        queryKey: [...teamKeys.space(userId, teamId), "detail"],
        queryFn: ({ signal }) => getTeam(teamId, signal),
        staleTime: 10_000,
        refetchOnWindowFocus: true,
        refetchInterval: () => (document.visibilityState === "visible" ? 30_000 : false),
        retry: false,
    });
    useEffect(() => {
        if (!(teamQuery.error instanceof ApiError) || ![401, 403, 404].includes(teamQuery.error.status || 0)) return;
        void queryClient.cancelQueries({ queryKey: teamKeys.space(userId, teamId) });
        queryClient.removeQueries({ predicate: (query) => query.queryKey[0] === "teams" && query.queryKey[1] === userId && query.queryKey[3] === teamId && query.queryKey[4] !== "detail" });
        void queryClient.invalidateQueries({ queryKey: teamKeys.list(userId) });
        void queryClient.invalidateQueries({ queryKey: teamKeys.credits(userId) });
    }, [queryClient, teamId, teamQuery.error, userId]);
    if (teamQuery.isError)
        return (
            <WorkspacePage>
                <PageHeader title="团队空间无法访问" />
                <div className="mt-5">
                    <TeamQueryError error={teamQuery.error} retry={teamQuery.refetch} />
                </div>
                <Link className="mt-4 inline-block text-sm text-[var(--jm-accent)] underline" to="/teams">
                    返回我的团队
                </Link>
            </WorkspacePage>
        );
    if (!teamQuery.data)
        return (
            <WorkspacePage>
                <WorkspaceLoadingState label="正在验证团队身份" detail="正在加载团队成员与额度。" rows={2} />
            </WorkspacePage>
        );
    return <Outlet key={`${userId}:${teamId}`} context={teamQuery.data} />;
}
