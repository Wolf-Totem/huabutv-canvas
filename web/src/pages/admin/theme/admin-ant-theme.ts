import type { ThemeConfig } from "antd";
import { theme as antdTheme } from "antd";

/** 后台固定使用 MaomaoTV (MMT) 中性浅色，与用户端暗黑皮肤和主题完全隔离。 */
export function getIsolatedAdminAntTheme(): ThemeConfig {
    const text = "#0a0a0a";
    const textSecondary = "#525252";
    const canvas = "#ffffff";
    const surface = "#ffffff";
    const surfaceMuted = "#f5f5f5";
    const border = "#e8e8e8";
    const primary = "#070707";
    const primaryFg = "#fafafa";
    const hover = "#303030";
    const active = "#404040";
    const danger = "#dc2626";
    const success = "#15803d";
    const warning = "#b45309";
    const info = "#2563eb";
    const switchOn = "#16a34a";
    const switchOff = "#d4d4d4";

    return {
        algorithm: antdTheme.defaultAlgorithm,
        cssVar: { key: "admin-console-light" },
        token: {
            fontFamily: "var(--admin-font)",
            fontFamilyCode: "var(--admin-font-mono)",
            fontSize: 14,
            fontSizeSM: 12,
            lineHeight: 20 / 14,
            borderRadius: 8,
            borderRadiusLG: 12,
            borderRadiusSM: 4,
            controlHeight: 32,
            controlHeightSM: 28,
            controlHeightLG: 36,
            lineWidth: 1,
            controlOutlineWidth: 0,
            colorPrimary: primary,
            colorPrimaryHover: hover,
            colorPrimaryActive: active,
            colorText: text,
            colorTextSecondary: textSecondary,
            colorTextTertiary: textSecondary,
            colorBgBase: canvas,
            colorBgContainer: surface,
            colorBgElevated: surface,
            colorBgLayout: canvas,
            colorBorder: border,
            colorBorderSecondary: border,
            colorSuccess: success,
            colorWarning: warning,
            colorError: danger,
            colorInfo: info,
            colorLink: text,
            colorLinkHover: hover,
            boxShadow: "none",
            boxShadowSecondary: "0 16px 40px rgba(15, 23, 42, 0.16)",
            motionDurationFast: "0.15s",
            motionDurationMid: "0.15s",
            motionDurationSlow: "0.18s",
        },
        components: {
            Button: {
                borderRadius: 8,
                borderRadiusSM: 8,
                borderRadiusLG: 8,
                fontWeight: 500,
                contentFontSize: 14,
                contentFontSizeSM: 12.8,
                contentFontSizeLG: 14,
                paddingInline: 12,
                paddingInlineSM: 8,
                paddingInlineLG: 16,
                iconGap: 6,
                onlyIconSize: 16,
                onlyIconSizeSM: 14,
                onlyIconSizeLG: 16,
                primaryShadow: "none",
                defaultShadow: "none",
                dangerShadow: "none",
                dangerColor: "var(--button-danger-fg)",
                colorPrimary: primary,
                colorPrimaryHover: hover,
                colorPrimaryActive: active,
                defaultBg: "var(--button-secondary-bg)",
                defaultColor: "var(--button-secondary-fg)",
                defaultBorderColor: "var(--button-secondary-border)",
                defaultHoverBg: "var(--button-secondary-hover-bg)",
                defaultHoverColor: "var(--button-secondary-fg)",
                defaultHoverBorderColor: "var(--button-secondary-hover-border)",
                defaultActiveBg: "var(--button-secondary-active-bg)",
                defaultActiveColor: "var(--button-secondary-fg)",
                defaultActiveBorderColor: "var(--button-secondary-hover-border)",
                defaultBgDisabled: "var(--button-secondary-bg)",
                textTextColor: "var(--button-ghost-fg)",
                textTextHoverColor: "var(--button-ghost-hover-fg)",
                textTextActiveColor: "var(--button-ghost-hover-fg)",
                textHoverBg: "var(--button-ghost-hover-bg)",
                colorFill: "var(--button-ghost-active-bg)",
                primaryColor: primaryFg,
            },
            Input: {
                borderRadius: 8,
                activeShadow: "none",
                activeBorderColor: "var(--admin-input-focus-border)",
                paddingInline: 12,
                activeBg: surface,
                hoverBg: surface,
            },
            InputNumber: {
                borderRadius: 8,
                activeShadow: "none",
                activeBorderColor: "var(--admin-input-focus-border)",
                activeBg: surface,
                hoverBg: surface,
            },
            Select: {
                borderRadius: 8,
                activeOutlineColor: "transparent",
                activeBorderColor: "var(--admin-input-focus-border)",
                optionPadding: "7px 10px",
                optionSelectedBg: surfaceMuted,
                optionActiveBg: surfaceMuted,
            },
            DatePicker: {
                activeShadow: "none",
                activeBorderColor: "var(--admin-input-focus-border)",
            },
            Switch: {
                colorPrimary: switchOn,
                colorPrimaryHover: switchOn,
                colorTextQuaternary: switchOff,
                colorTextTertiary: switchOff,
            },
            Table: {
                headerBg: surfaceMuted,
                headerColor: textSecondary,
                headerSplitColor: "transparent",
                borderColor: border,
                rowHoverBg: surfaceMuted,
                cellPaddingBlock: 6,
                cellPaddingBlockMD: 6,
                cellPaddingBlockSM: 4,
                cellPaddingInline: 12,
                cellPaddingInlineSM: 8,
            },
            Tabs: {
                horizontalItemPadding: "8px 0",
                itemColor: textSecondary,
                itemSelectedColor: text,
                inkBarColor: text,
            },
            Drawer: {
                colorBgElevated: surface,
                paddingLG: 16,
            },
            Modal: {
                borderRadiusLG: 12,
                contentBg: surface,
                headerBg: surface,
            },
            Tooltip: {
                borderRadius: 8,
                colorBgSpotlight: "#111111",
                colorTextLightSolid: "#ffffff",
            },
            Dropdown: {
                borderRadiusLG: 12,
                controlItemBgHover: surfaceMuted,
                paddingBlock: 4,
            },
            Form: {
                itemMarginBottom: 14,
                labelFontSize: 14,
            },
            Segmented: {
                itemSelectedBg: surface,
                trackBg: surfaceMuted,
            },
            Card: {
                boxShadow: "none",
                boxShadowTertiary: "none",
            },
            Message: {
                borderRadiusLG: 12,
                contentPadding: "8px 14px",
            },
        },
    };
}
