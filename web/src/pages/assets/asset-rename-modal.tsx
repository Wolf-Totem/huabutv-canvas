import { useState } from "react";
import { ShadcnButton, ShadcnDialog, ShadcnDialogContent, ShadcnDialogTitle, ShadcnInput, ShadcnLabel, useShadcnFeedback } from "@/components/ui/shadcn";
import { upsertRemoteAsset } from "@/services/api/user-data";
import { loadAssetsForUse } from "@/services/user-data-sync";
import { flushAssetStorePersistence, useAssetStore } from "@/stores/use-asset-store";
import type { LibraryAsset } from "./asset-library-format";

export function AssetRenameModal({ asset, onClose, onSaved }: { asset: LibraryAsset; onClose: () => void; onSaved: (id: string, title: string) => Promise<void> }) {
    const { message } = useShadcnFeedback();
    const [title, setTitle] = useState(asset.title);
    const [saving, setSaving] = useState(false);
    const save = async () => {
        const name = title.trim();
        if (!name || saving) return;
        setSaving(true);
        try {
            // 分页卡片只含展示字段；重命名前读取完整最新素材，保留媒体、认证与业务引用。
            await loadAssetsForUse([asset.id], { refresh: true });
            const current = useAssetStore.getState().assets.find((item) => item.id === asset.id);
            if (!current) throw new Error("素材不存在，请刷新后重试");
            await upsertRemoteAsset({ ...current, title: name, updatedAt: new Date().toISOString() });
            useAssetStore.getState().updateAsset(asset.id, { title: name });
            await flushAssetStorePersistence();
            await onSaved(asset.id, name);
            message.success("素材名称已保存");
            onClose();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存素材名称失败");
        } finally {
            setSaving(false);
        }
    };
    return (
        <ShadcnDialog
            open
            onOpenChange={(nextOpen) => {
                if (!nextOpen && !saving) onClose();
            }}
        >
            <ShadcnDialogContent className="max-w-md">
                <ShadcnDialogTitle className="text-base font-semibold">修改素材名称</ShadcnDialogTitle>
                <div className="mt-4 space-y-2">
                    <ShadcnLabel htmlFor="asset-rename-title">素材名称</ShadcnLabel>
                    <ShadcnInput
                        id="asset-rename-title"
                        autoFocus
                        value={title}
                        maxLength={200}
                        disabled={saving}
                        onChange={(event) => setTitle(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === "Enter") {
                                event.preventDefault();
                                void save();
                            }
                        }}
                    />
                </div>
                <div className="mt-5 flex items-center justify-end gap-2">
                    <ShadcnButton variant="outline" size="sm" disabled={saving} onClick={onClose}>
                        取消
                    </ShadcnButton>
                    <ShadcnButton variant="primary" size="sm" loading={saving} disabled={!title.trim() || title.trim() === asset.title} onClick={() => void save()}>
                        保存
                    </ShadcnButton>
                </div>
            </ShadcnDialogContent>
        </ShadcnDialog>
    );
}
