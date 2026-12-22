import { useState } from "react";
import { FileCode2, Folder, GitCompareArrows, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { WorkspaceFileNode } from "@/lib/types";

interface WorkspacePanelProps {
  open: boolean;
  files: WorkspaceFileNode[];
  selectedPath: string | null;
  fileContent: string;
  diffText: string;
  onSelectFile: (path: string) => void;
  onRefresh: () => void;
}

export function WorkspacePanel({
  open,
  files,
  selectedPath,
  fileContent,
  diffText,
  onSelectFile,
  onRefresh,
}: WorkspacePanelProps) {
  const [tab, setTab] = useState<"files" | "diff">("files");
  const visibleFiles = files.filter(
    (f) => !f.path.includes("__pycache__") && !f.path.endsWith(".pyc"),
  );

  return (
    <aside
      aria-hidden={!open}
      className={cn(
        "drawer-panel absolute inset-y-0 right-0 z-30 flex w-72 flex-col border-l border-zinc-800/90 bg-zinc-950/92 shadow-2xl backdrop-blur-xl xl:w-80",
        open
          ? "translate-x-0 opacity-100"
          : "pointer-events-none translate-x-full opacity-0",
      )}
    >
      <div className="flex items-center justify-between border-b border-zinc-800/80 px-3 py-2">
        <div className="relative grid grid-cols-2 rounded-lg border border-zinc-800 bg-zinc-900 p-0.5">
          <div
            className="pointer-events-none absolute inset-y-0.5 left-0.5 w-[calc(50%-2px)] rounded-md bg-zinc-800 transition-transform duration-200 ease-[var(--ease-out)]"
            style={{
              transform: tab === "files" ? "translateX(0%)" : "translateX(100%)",
            }}
          />
          <button
            type="button"
            onClick={() => setTab("files")}
            className={cn(
              "relative z-10 inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors duration-150",
              tab === "files" ? "text-white" : "text-zinc-400 hover:text-zinc-200",
            )}
          >
            <FileCode2 className="h-3.5 w-3.5" />
            Files
          </button>
          <button
            type="button"
            onClick={() => setTab("diff")}
            className={cn(
              "relative z-10 inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors duration-150",
              tab === "diff" ? "text-white" : "text-zinc-400 hover:text-zinc-200",
            )}
          >
            <GitCompareArrows className="h-3.5 w-3.5" />
            Diff
          </button>
        </div>

        <Button
          variant="ghost"
          size="sm"
          onClick={onRefresh}
          title="Refresh workspace"
        >
          <RefreshCw className="h-3.5 w-3.5" />
        </Button>
      </div>

      {tab === "files" ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="max-h-56 overflow-y-auto border-b border-zinc-800/80 p-2">
            {visibleFiles.length === 0 ? (
              <div className="px-2 py-3 text-xs text-zinc-500">
                Empty workspace
              </div>
            ) : (
              <ul className="space-y-0.5">
                {visibleFiles.map((f) => (
                  <li key={f.path}>
                    <button
                      type="button"
                      disabled={f.is_dir}
                      onClick={() => onSelectFile(f.path)}
                      className={cn(
                        "interactive-item flex w-full items-center gap-2 rounded-md px-2 py-1 text-left font-mono text-[11px]",
                        selectedPath === f.path
                          ? "bg-zinc-800 text-white"
                          : "text-zinc-300 hover:bg-zinc-900",
                        f.is_dir && "cursor-default text-zinc-500",
                      )}
                    >
                      {f.is_dir ? (
                        <Folder className="h-3.5 w-3.5 shrink-0 text-zinc-500" />
                      ) : (
                        <FileCode2 className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
                      )}
                      <span className="truncate">{f.path}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          <div className="min-h-0 flex-1 overflow-auto p-3">
            {selectedPath ? (
              <>
                <div className="mb-2 font-mono text-[11px] text-zinc-400">
                  {selectedPath}
                </div>
                <pre className="whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-200">
                  {fileContent}
                </pre>
              </>
            ) : (
              <div className="text-xs text-zinc-500">
                Select a file above to inspect its contents.
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="min-h-0 flex-1 overflow-auto p-3">
          {diffText ? (
            <pre className="whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-200">
              {diffText}
            </pre>
          ) : (
            <div className="text-xs text-zinc-500">
              No uncommitted changes yet.
            </div>
          )}
        </div>
      )}
    </aside>
  );
}
