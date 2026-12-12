import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { useLocation } from "react-router";

import { getActiveUserScope } from "@/lib/user-scope";
import { creationAttachmentKind, creationAttachmentPreview } from "@/pages/create/creation-assets";
import type { CreationConversation, CreationMode } from "@/pages/create/creation-types";
import { loadCreationConversations } from "@/services/creation-conversation-store";
import { readCreationConversationNavigation, readCreationConversationSnapshot, subscribeCreationConversationSnapshot, writeCreationConversationSnapshot } from "@/services/creation-conversation-snapshot";
import { useUserStore } from "@/stores/use-user-store";

export function useCreationSidebarHistory(userId: string) {
    const { pathname } = useLocation();
    const hydrated = useUserStore((state) => state.hydrated);
    const readSnapshot = useCallback(() => readCreationConversationSnapshot<CreationConversation>(userId), [userId]);
    const readNavigation = useCallback(() => readCreationConversationNavigation(userId), [userId]);
    const conversations = useSyncExternalStore(subscribeCreationConversationSnapshot, readSnapshot, readSnapshot);
    const navigation = useSyncExternalStore(subscribeCreationConversationSnapshot, readNavigation, readNavigation);
    const [attempt, setAttempt] = useState(0);
    const [failure, setFailure] = useState<{ userId: string; message: string } | null>(null);
    useEffect(() => {
        if (!hydrated || getActiveUserScope() !== userId) return;
        setFailure(null);
        if (readCreationConversationSnapshot(userId) !== null) return;
        let cancelled = false;
        void loadCreationConversations<CreationConversation>()
            .then((stored) => {
                if (cancelled || getActiveUserScope() !== userId) return;
                // 首页在等待期间可能已发布更新，不用迟到的磁盘快照覆盖它。
                if (readCreationConversationSnapshot(userId) === null) writeCreationConversationSnapshot(userId, stored || []);
            })
            .catch((error: unknown) => {
                if (!cancelled && getActiveUserScope() === userId) setFailure({ userId, message: error instanceof Error ? error.message : "读取创作对话失败" });
            });
        return () => {
            cancelled = true;
        };
    }, [userId, hydrated, attempt]);
    const items = useMemo(
        () =>
            (conversations || [])
                .filter((conversation) => conversation.messages.length > 0)
                .map((conversation) => {
                    let mode: CreationMode = "text";
                    let previewStorageKey = "";
                    let previewUrl = "";
                    for (let index = conversation.messages.length - 1; index >= 0; index--) {
                        const msg = conversation.messages[index];
                        if (mode === "text" && (msg.mode === "video" || msg.mode === "image" || msg.mode === "audio")) {
                            mode = msg.mode;
                        }
                        if (!previewStorageKey && !previewUrl) {
                            if (msg.mode === "image") {
                                const key = msg.resultStorageKeys?.find((item) => Boolean(item));
                                const url = msg.resultUrls?.find((item) => Boolean(item));
                                if (key || url) {
                                    previewStorageKey = key || "";
                                    previewUrl = url || "";
                                }
                            }
                            if (!previewStorageKey && !previewUrl && msg.attachments?.length) {
                                const imgAtt = msg.attachments.find((att) => creationAttachmentKind(att) === "image");
                                if (imgAtt) {
                                    previewStorageKey = ("storageKey" in imgAtt && imgAtt.storageKey) || "";
                                    previewUrl = creationAttachmentPreview(imgAtt).url || "";
                                }
                            }
                        }
                    }
                    return { id: conversation.id, title: conversation.title, updatedAt: conversation.updatedAt, mode, previewStorageKey, previewUrl };
                })
                .sort((left, right) => (Date.parse(right.updatedAt) || 0) - (Date.parse(left.updatedAt) || 0) || left.id.localeCompare(right.id)),
        [conversations],
    );
    const error = failure?.userId === userId ? failure.message : "";
    const home = pathname === "/" || pathname === "/create";
    return {
        items,
        loading: !hydrated || (conversations === null && !error),
        error,
        refetch: () => setAttempt((value) => value + 1),
        activeId: home ? navigation?.activeId || "" : "",
        canSelect: home ? Boolean(navigation?.canSelect) : true,
    };
}
