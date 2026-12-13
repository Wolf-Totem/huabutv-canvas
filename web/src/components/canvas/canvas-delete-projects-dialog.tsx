import { useState } from "react";
import { useTranslation } from "react-i18next";

import { ShadcnButton, ShadcnDialog, ShadcnDialogContent, ShadcnDialogTitle, useShadcnFeedback } from "@/components/ui/shadcn";
import { deleteCanvasProjectsWithRemoteSync } from "@/services/user-data-sync";
import { useCanvasUiStore } from "@/stores/canvas/use-canvas-ui-store";
import { useAssetStore } from "@/stores/use-asset-store";

export function CanvasDeleteProjectsDialog() {
    const { t } = useTranslation();
    const { message } = useShadcnFeedback();
    const ids = useCanvasUiStore((state) => state.deleteProjectIds);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const removeSelectedIds = useCanvasUiStore((state) => state.removeSelectedProjectIds);
    const cleanupImages = useAssetStore((state) => state.cleanupImages);
    const [deleting, setDeleting] = useState(false);

    const confirm = async () => {
        setDeleting(true);
        try {
            await deleteCanvasProjectsWithRemoteSync(ids);
            void cleanupImages();
            removeSelectedIds(ids);
            setDeleteIds([]);
        } catch (error) {
            message.error(error instanceof Error ? t("canvasA.deleteProjects.failedWithReason", { reason: error.message }) : t("canvasA.deleteProjects.failed"));
        } finally {
            setDeleting(false);
        }
    };

    return (
        <ShadcnDialog
            open={ids.length > 0}
            onOpenChange={(nextOpen) => {
                if (!nextOpen && !deleting) setDeleteIds([]);
            }}
        >
            <ShadcnDialogContent closable={!deleting} className="max-w-md">
                <ShadcnDialogTitle className="mb-3 text-base font-semibold">{t("canvasA.deleteProjects.title")}</ShadcnDialogTitle>
                <p className="text-sm text-[var(--user-ink-muted)]">{t("canvasA.deleteProjects.body", { count: ids.length })}</p>
                <div className="mt-5 flex justify-end gap-2">
                    <ShadcnButton variant="outline" size="sm" disabled={deleting} onClick={() => setDeleteIds([])}>
                        {t("common.cancel")}
                    </ShadcnButton>
                    <ShadcnButton variant="destructive" size="sm" loading={deleting} onClick={() => void confirm()}>
                        {t("common.delete")}
                    </ShadcnButton>
                </div>
            </ShadcnDialogContent>
        </ShadcnDialog>
    );
}
