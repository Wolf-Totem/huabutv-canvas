import { formatCredits } from "@/constant/credits";
import { formatStorageCapacity, formatStorageDuration } from "@/lib/account-storage-usage";
import type { RedeemRewardSummary } from "@/services/api/wallet";

/** 从用户复制的任意文本（如“您的卡密：a1b2...”）里智能提取 32 位十六进制兑换码。 */
export function extractRedeemCode(raw: string): string {
    const trimmed = raw.trim();
    if (!trimmed) return "";
    const exactMatch = trimmed.match(/\b([a-f0-9]{32})\b/i);
    if (exactMatch) return exactMatch[1].toLowerCase();
    const compact = trimmed.replace(/[^a-f0-9]/gi, "").toLowerCase();
    if (compact.length === 32) return compact;
    const hexMatch = trimmed.match(/([a-f0-9]{32})/i);
    return hexMatch ? hexMatch[1].toLowerCase() : "";
}

/** 将后端返回的兑换权益汇总为大白话中文到账提示。 */
export function formatRedeemSuccessMessage(reward?: RedeemRewardSummary): string {
    if (!reward) return "兑换成功，权益已实时到账";
    if (reward.kind === "storage" && reward.storageBytes && reward.storageBytes > 0) {
        const capacity = formatStorageCapacity(reward.storageBytes);
        const duration = reward.storageDurationDays && reward.storageDurationDays > 0 ? formatStorageDuration(reward.storageDurationDays) : "永久有效";
        return `兑换成功！云端存储空间已扩容 +${capacity}（${duration}）`;
    }
    if (reward.kind === "membership" && reward.membershipDays && reward.membershipDays > 0) {
        const groupLabel = reward.membershipGroupName || reward.membershipGroup || "会员";
        const bonus = reward.amountMicrocredits && reward.amountMicrocredits > 0 ? `，另赠 ${formatCredits(reward.amountMicrocredits, 6)} 积分` : "";
        return `兑换成功！已开通「${groupLabel}」${reward.membershipDays} 天${bonus}`;
    }
    if (reward.amountMicrocredits && reward.amountMicrocredits > 0) {
        const scope = reward.allowedCapability === "image" ? "（仅限图片）" : reward.allowedCapability === "video" ? "（仅限视频）" : "";
        return `兑换成功！已到账 ${formatCredits(reward.amountMicrocredits, 6)} 积分${scope}`;
    }
    return "兑换成功，权益已实时到账";
}
