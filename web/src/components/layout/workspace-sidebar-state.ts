export const WORKSPACE_SIDEBAR_STORAGE_KEY = "yingce:workspace-sidebar-collapsed";
export const WORKSPACE_SIDEBAR_CHANGE_EVENT = "workspace:sidebar-collapsed-change";

type WorkspaceSidebarStorage = Pick<Storage, "getItem" | "setItem">;

function workspaceSidebarStorage(storage?: WorkspaceSidebarStorage) {
    if (storage) return storage;
    if (typeof window === "undefined") return undefined;
    try {
        return window.localStorage;
    } catch {
        return undefined;
    }
}

export function readWorkspaceSidebarCollapsed(storage?: WorkspaceSidebarStorage) {
    try {
        const value = workspaceSidebarStorage(storage)?.getItem(WORKSPACE_SIDEBAR_STORAGE_KEY);
        // 默认采用即梦式极简图标窄栏（true），用户主动展开过（"0"）则尊重用户选择。
        return value === null || value === undefined ? true : value === "1";
    } catch {
        return true;
    }
}

export function writeWorkspaceSidebarCollapsed(collapsed: boolean, storage?: WorkspaceSidebarStorage) {
    try {
        workspaceSidebarStorage(storage)?.setItem(WORKSPACE_SIDEBAR_STORAGE_KEY, collapsed ? "1" : "0");
    } catch {
        // localStorage 不可用时保留当前内存状态，不能阻断侧栏交互。
    }
}

export function publishWorkspaceSidebarCollapsed(collapsed: boolean) {
    writeWorkspaceSidebarCollapsed(collapsed);
    window.dispatchEvent(new CustomEvent(WORKSPACE_SIDEBAR_CHANGE_EVENT, { detail: { collapsed } }));
}

export function subscribeWorkspaceSidebarCollapsed(onChange: (collapsed: boolean) => void) {
    const handleChange = (event: Event) => onChange(Boolean((event as CustomEvent<{ collapsed?: boolean }>).detail?.collapsed));
    const handleStorage = (event: StorageEvent) => {
        if (event.key === WORKSPACE_SIDEBAR_STORAGE_KEY) onChange(event.newValue === "1");
    };
    window.addEventListener(WORKSPACE_SIDEBAR_CHANGE_EVENT, handleChange);
    window.addEventListener("storage", handleStorage);
    return () => {
        window.removeEventListener(WORKSPACE_SIDEBAR_CHANGE_EVENT, handleChange);
        window.removeEventListener("storage", handleStorage);
    };
}
