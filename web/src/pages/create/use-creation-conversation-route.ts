import { useEffect, useRef } from "react";
import { useLocation, useSearchParams } from "react-router";

import { clearCreationConversationNavigation, publishCreationConversationNavigation } from "@/services/creation-conversation-snapshot";

/** 侧栏和历史抽屉共用首页状态；URL 只携带对话身份，不携带消息。 */
export function useCreationConversationRoute({
    scope,
    ready,
    activeId,
    canSelect,
    ids,
    onSelect,
    onNew,
    onHome,
}: {
    scope: string;
    ready: boolean;
    activeId: string;
    canSelect: boolean;
    ids: readonly string[];
    onSelect: (id: string) => void;
    onNew: () => string;
    onHome?: () => void;
}) {
    const [params, setParams] = useSearchParams();
    const { key } = useLocation();
    const requested = params.get("conversation");
    const handled = useRef("");
    const latest = useRef({ ids, onSelect, onNew, onHome });
    latest.current = { ids, onSelect, onNew, onHome };
    const selectRoute = (id: string) => {
        setParams(
            (current) => {
                const next = new URLSearchParams(current);
                if (id) next.set("conversation", id);
                else next.delete("conversation");
                return next;
            },
            { replace: true },
        );
    };

    useEffect(() => {
        publishCreationConversationNavigation(scope, ready ? activeId : "", ready && canSelect);
    }, [scope, ready, activeId, canSelect]);
    useEffect(() => () => clearCreationConversationNavigation(scope), [scope]);

    useEffect(() => {
        if (!ready) return;
        // 明确回到无 conversation 参数的首页路径（如点左侧「创作」或从其他页面切回 /）：
        // 恢复到空白创作首页，避免一直卡在上一次点开的对话历史里回不去首页。
        if (!requested) {
            const homeIdentity = `${scope}:${key}:home`;
            if (handled.current === homeIdentity) return;
            handled.current = homeIdentity;
            if (canSelect && latest.current.onHome) {
                latest.current.onHome();
            }
            return;
        }
        const identity = `${scope}:${key}:${requested}`;
        if (handled.current === identity) return;
        handled.current = identity;
        if (requested === activeId) return;
        // 忙碌时拒绝本次切换，不把它排队到生成结束后偷偷执行。
        if (!canSelect || (requested !== "new" && !latest.current.ids.includes(requested))) {
            selectRoute(activeId);
            return;
        }
        if (requested === "new") {
            selectRoute(latest.current.onNew());
        } else {
            latest.current.onSelect(requested);
        }
    }, [scope, key, requested, ready, activeId, canSelect]);

    return selectRoute;
}
