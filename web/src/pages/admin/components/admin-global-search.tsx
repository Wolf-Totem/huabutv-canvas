import { Search } from "lucide-react";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { useNavigate } from "react-router";

import { searchAdminNavigation, type AdminSearchEntry } from "../lib/navigation-search";
import { AdminModal } from "../ui/overlays";
import "./admin-global-search.css";

export function AdminGlobalSearch({ entries, open, onClose }: { entries: readonly AdminSearchEntry[]; open: boolean; onClose: () => void }) {
    const navigate = useNavigate();
    const inputRef = useRef<HTMLInputElement>(null);
    const [query, setQuery] = useState("");
    const [activeIndex, setActiveIndex] = useState(0);
    const results = searchAdminNavigation(entries, query);

    useEffect(() => {
        setActiveIndex(0);
    }, [query, open]);

    const selectEntry = (entry: AdminSearchEntry | undefined) => {
        if (!entry) return;
        onClose();
        navigate(entry.path);
    };

    const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
        if (event.key === "ArrowDown") {
            event.preventDefault();
            if (results.length) setActiveIndex((current) => (current + 1) % results.length);
        } else if (event.key === "ArrowUp") {
            event.preventDefault();
            if (results.length) setActiveIndex((current) => (current - 1 + results.length) % results.length);
        } else if (event.key === "Enter") {
            event.preventDefault();
            selectEntry(results[activeIndex] ?? results[0]);
        }
    };

    return (
        <AdminModal
            flush
            title="搜索后台功能"
            classNames={{ header: "sr-only" }}
            rootClassName="admin-search-dialog"
            closable={false}
            open={open}
            onCancel={onClose}
            afterOpenChange={(visible) => visible && inputRef.current?.focus()}
            afterClose={() => setQuery("")}
            footer={null}
            width={480}
        >
            <div className="admin-search-bar">
                <label className="admin-search-field">
                    <Search aria-hidden="true" size={16} />
                    <input
                        ref={inputRef}
                        type="text"
                        value={query}
                        aria-label="搜索后台页面"
                        placeholder="搜索页面或功能…"
                        onChange={(event) => setQuery(event.target.value)}
                        onKeyDown={handleKeyDown}
                    />
                </label>
                <button type="button" className="admin-search-dismiss" aria-label="关闭搜索" onClick={onClose}>
                    Esc
                </button>
            </div>
            <div className="admin-search-results" role="listbox" aria-label="后台页面">
                {results.length ? (
                    results.map((entry, index) => (
                        <button
                            key={entry.path}
                            type="button"
                            role="option"
                            aria-selected={index === activeIndex}
                            data-highlighted={index === activeIndex ? "true" : undefined}
                            className="admin-search-result"
                            onMouseEnter={() => setActiveIndex(index)}
                            onClick={() => selectEntry(entry)}
                        >
                            <span>{entry.label}</span>
                            <small>{entry.group}</small>
                        </button>
                    ))
                ) : (
                    <div className="admin-search-empty" role="status">
                        未找到对应后台页面
                    </div>
                )}
            </div>
        </AdminModal>
    );
}
