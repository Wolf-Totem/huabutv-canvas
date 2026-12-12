import copy from "copy-to-clipboard";
import { useShadcnFeedback } from "@/components/ui/shadcn";

const COPIED_HINT = "已复制";

export function useCopyText() {
    const feedback = useShadcnFeedback().message;
    return (value: string, successText = COPIED_HINT) => {
        copy(String(value));
        feedback.success(successText);
    };
}
