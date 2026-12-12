import type { ReactNode } from "react";

import { ShadcnFeedbackProvider } from "@/components/ui/shadcn";

/** Toast 全站统一配置（保留常量导出供兼容模块读取）。 */
export const APP_MESSAGE_CONFIG = { duration: 3, maxCount: 3, top: 16 } as const;
export const APP_NOTIFICATION_CONFIG = { duration: 4.5, maxCount: 3, placement: "topRight" } as const;

/** 统一反馈入口：纯零 AntD 的 ShadcnFeedbackProvider，不再在应用根部拉入整包 Ant Design。 */
export function AppFeedbackProvider({ children }: { children: ReactNode }) {
    return <ShadcnFeedbackProvider>{children}</ShadcnFeedbackProvider>;
}
