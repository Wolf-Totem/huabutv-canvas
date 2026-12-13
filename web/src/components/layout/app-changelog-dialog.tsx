import { ScrollText } from "lucide-react";
import ReactMarkdown from "react-markdown";
import { useTranslation } from "react-i18next";

import { ShadcnDialog, ShadcnDialogContent, ShadcnDialogTitle } from "@/components/ui/shadcn";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { updateAnnouncementVersion } from "@/lib/update-announcement";
import { UpdateAnnouncementContent } from "./update-announcement-content";

export function AppChangelogDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
    const { t } = useTranslation();
    const updates = useAppearanceStore((state) => state.appearance.updates);
    const custom = Boolean(updates?.enabled);
    const version = updateAnnouncementVersion(updates, __APP_VERSION__);

    return (
        <ShadcnDialog
            open={open}
            onOpenChange={(nextOpen) => {
                if (!nextOpen) onClose();
            }}
        >
            <ShadcnDialogContent className="app-changelog-modal max-w-[820px] gap-0 overflow-hidden p-0">
                <div className="app-changelog-modal-header">
                    <ShadcnDialogTitle className="app-changelog-heading">
                        <span className="app-changelog-heading-icon">
                            <ScrollText className="size-4" />
                        </span>
                        <div className="app-changelog-heading-copy">
                            <div className="app-changelog-heading-title">{custom ? t("account.layout.changelog.announcements") : t("account.layout.changelog.log")}</div>
                            <div className="app-changelog-heading-description">{custom ? t("account.layout.changelog.announcementsDescription") : t("account.layout.changelog.logDescription")}</div>
                        </div>
                        <span className="app-changelog-current-version">{t("account.layout.changelog.currentVersion", { version })}</span>
                    </ShadcnDialogTitle>
                </div>
                <div className="app-changelog-scroll thin-scrollbar">
                    {custom && updates ? (
                        <UpdateAnnouncementContent value={updates} />
                    ) : (
                        <ReactMarkdown
                            components={{
                                h1: () => null,
                                h2: ({ children }) => {
                                    const label = String(children);
                                    const latest = label === "Unreleased";

                                    return (
                                        <h3 className={`app-changelog-section-heading${latest ? " is-latest" : ""}`}>
                                            <span className="app-changelog-section-marker" aria-hidden="true" />
                                            <span>{latest ? t("account.layout.changelog.unreleased") : label}</span>
                                            {latest ? <span className="app-changelog-latest-badge">{t("account.layout.changelog.latest")}</span> : null}
                                        </h3>
                                    );
                                },
                                ul: ({ children }) => <ul className="app-changelog-list">{children}</ul>,
                                li: ({ children }) => <li>{children}</li>,
                                p: ({ children }) => <p className="app-changelog-paragraph">{children}</p>,
                                code: ({ children }) => <code className="app-changelog-code">{children}</code>,
                            }}
                        >
                            {__APP_CHANGELOG__}
                        </ReactMarkdown>
                    )}
                </div>
            </ShadcnDialogContent>
        </ShadcnDialog>
    );
}
