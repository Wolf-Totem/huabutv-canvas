import { useRef } from "react";
import { Excalidraw } from "@excalidraw/excalidraw";
import "@excalidraw/excalidraw/index.css";
import { Save, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useGlobalConfigStore } from "@/stores/use-global-config-store";

type ExcalidrawData = {
  elements?: readonly unknown[];
};

export default function ExcalidrawModal({
  title,
  initialElements,
  onSave,
  onClose,
}: {
  title: string;
  initialElements: unknown[];
  onSave: (elements: unknown[]) => void;
  onClose: () => void;
}) {
  const theme = useGlobalConfigStore((s) => s.theme);
  const latestRef = useRef<unknown[]>(initialElements);

  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-background">
      <div className="flex h-12 shrink-0 items-center justify-between border-b border-border bg-card px-4">
        <div className="flex items-center gap-2 text-sm font-semibold">
          <span>Excalidraw 白板</span>
          <span className="text-muted-foreground">· {title}</span>
        </div>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            onClick={() => {
              onSave(latestRef.current);
              onClose();
            }}
          >
            <Save className="h-4 w-4" />
            保存回画布节点
          </Button>
          <Button size="sm" variant="outline" onClick={onClose}>
            <X className="h-4 w-4" />
            关闭
          </Button>
        </div>
      </div>
      <div className="flex-1">
        <Excalidraw
          theme={theme}
          initialData={{ elements: (initialElements || []) as never } as ExcalidrawData as never}
          onChange={(elements) => {
            latestRef.current = [...elements];
          }}
        />
      </div>
    </div>
  );
}
