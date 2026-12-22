import { useEffect, useMemo, useState } from "react";
import {
  FileCode2,
  Folder,
  GitCompareArrows,
  Loader2,
  MonitorPlay,
  Play,
  RefreshCw,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { WorkspaceFileNode } from "@/lib/types";

interface WorkspacePanelProps {
  open: boolean;
  sessionId: string | null;
  files: WorkspaceFileNode[];
  selectedPath: string | null;
  fileContent: string;
  diffText: string;
  onSelectFile: (path: string) => void;
  onRefresh: () => void;
}

export function WorkspacePanel({
  open,
  sessionId,
  files,
  selectedPath,
  fileContent,
  diffText,
  onSelectFile,
  onRefresh,
}: WorkspacePanelProps) {
  const [tab, setTab] = useState<"files" | "diff" | "preview">("files");
  const [selectedPy, setSelectedPy] = useState("");
  const [capturing, setCapturing] = useState(false);
  const [previewErr, setPreviewErr] = useState<string | null>(null);
  const [previewNonce, setPreviewNonce] = useState(0);

  const visibleFiles = useMemo(
    () =>
      files.filter(
        (f) =>
          !f.path.includes("__pycache__") &&
          !f.path.endsWith(".pyc") &&
          !f.path.startsWith(".harness_logs") &&
          f.path !== ".preview.png",
      ),
    [files],
  );

  const htmlFile = useMemo(() => {
    const index = files.find(
      (f) => !f.is_dir && f.path.toLowerCase() === "index.html",
    );
    if (index) return index.path;
    return files.find((f) => !f.is_dir && f.path.endsWith(".html"))?.path ?? null;
  }, [files]);

  const pyFiles = useMemo(
    () =>
      files
        .filter((f) => !f.is_dir && f.path.endsWith(".py"))
        .map((f) => f.path),
    [files],
  );

  const imageFiles = useMemo(
    () =>
      files
        .filter(
          (f) =>
            !f.is_dir && /\.(png|jpe?g|webp|gif|svg)$/i.test(f.path),
        )
        .map((f) => f.path),
    [files],
  );

  const selectedIsImage =
    selectedPath !== null && /\.(png|jpe?g|webp|gif|svg)$/i.test(selectedPath);

  useEffect(() => {
    if (pyFiles.length === 0) {
      setSelectedPy("");
      return;
    }
    if (!selectedPy || !pyFiles.includes(selectedPy)) {
      const gui = pyFiles.find((p) => p.toLowerCase().includes("gui"));
      setSelectedPy(gui ?? pyFiles[0]);
    }
  }, [pyFiles, selectedPy]);

  const handleCapture = async () => {
    if (!sessionId || !selectedPy) return;
    setCapturing(true);
    setPreviewErr(null);
    try {
      await api.capturePreview(sessionId, selectedPy);
      setPreviewNonce(Date.now());
      onRefresh();
    } catch (err) {
      setPreviewErr(
        err instanceof Error ? err.message : "Failed to render GUI preview",
      );
    } finally {
      setCapturing(false);
    }
  };

  const tabIdx = tab === "files" ? 0 : tab === "diff" ? 1 : 2;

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
      <div className="flex items-center justify-between border-b border-zinc-800/80 px-2.5 py-2">
        <div className="relative grid grid-cols-3 rounded-lg border border-zinc-800 bg-zinc-900 p-0.5">
          <div
            className="pointer-events-none absolute inset-y-0.5 left-0.5 w-[calc((100%-4px)/3)] rounded-md bg-zinc-800 transition-transform duration-200 ease-[var(--ease-out)]"
            style={{ transform: `translateX(${tabIdx * 100}%)` }}
          />
          <button
            type="button"
            onClick={() => setTab("files")}
            className={cn(
              "relative z-10 inline-flex items-center justify-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium transition-colors duration-150",
              tab === "files" ? "text-white" : "text-zinc-400 hover:text-zinc-200",
            )}
          >
            <FileCode2 className="h-3 w-3" />
            Files
          </button>
          <button
            type="button"
            onClick={() => setTab("diff")}
            className={cn(
              "relative z-10 inline-flex items-center justify-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium transition-colors duration-150",
              tab === "diff" ? "text-white" : "text-zinc-400 hover:text-zinc-200",
            )}
          >
            <GitCompareArrows className="h-3 w-3" />
            Diff
          </button>
          <button
            type="button"
            onClick={() => {
              setTab("preview");
              setPreviewNonce(Date.now());
            }}
            className={cn(
              "relative z-10 inline-flex items-center justify-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium transition-colors duration-150",
              tab === "preview"
                ? "text-white"
                : "text-zinc-400 hover:text-zinc-200",
            )}
          >
            <MonitorPlay className="h-3 w-3" />
            Preview
          </button>
        </div>

        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setPreviewNonce(Date.now());
            onRefresh();
          }}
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
                {selectedIsImage && sessionId ? (
                  <img
                    src={`/api/sessions/${sessionId}/preview/file/${selectedPath}?t=${previewNonce}`}
                    alt={selectedPath}
                    className="w-full rounded-lg border border-zinc-800 bg-black object-contain"
                  />
                ) : (
                  <pre className="whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-200">
                    {fileContent}
                  </pre>
                )}
              </>
            ) : (
              <div className="text-xs text-zinc-500">
                Select a file above to inspect its contents.
              </div>
            )}
          </div>
        </div>
      ) : tab === "diff" ? (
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
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-auto p-3">
          {sessionId && htmlFile && (
            <div className="flex min-h-[280px] flex-1 flex-col overflow-hidden rounded-xl border border-zinc-800 bg-white">
              <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-900 px-2.5 py-1 text-[10px] text-zinc-400">
                <span className="font-mono">{htmlFile}</span>
                <span>sandboxed iframe</span>
              </div>
              <iframe
                title="Workspace HTML Preview"
                sandbox="allow-scripts"
                src={`/api/sessions/${sessionId}/preview/file/${htmlFile}?t=${previewNonce}`}
                className="min-h-[240px] w-full flex-1 bg-white"
              />
            </div>
          )}

          {sessionId && pyFiles.length > 0 && (
            <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-900/60 p-2.5">
              <div className="text-[11px] font-medium text-zinc-300">
                Python GUI (Xvfb Sandbox Render)
              </div>
              <div className="flex gap-1.5">
                <select
                  aria-label="Python GUI script"
                  value={selectedPy}
                  onChange={(e) => setSelectedPy(e.target.value)}
                  className="h-7 min-w-0 flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-2 font-mono text-[11px] text-zinc-200"
                >
                  {pyFiles.map((p) => (
                    <option key={p} value={p}>
                      {p}
                    </option>
                  ))}
                </select>
                <Button
                  size="sm"
                  className="h-7"
                  disabled={capturing || !selectedPy}
                  onClick={handleCapture}
                >
                  {capturing ? (
                    <Loader2 className="h-3 w-3 animate-spin" />
                  ) : (
                    <Play className="h-3 w-3" />
                  )}
                  Render
                </Button>
              </div>
              {previewErr && (
                <div className="text-[11px] text-red-400">{previewErr}</div>
              )}
            </div>
          )}

          {sessionId &&
            imageFiles.map((imgPath) => (
              <div
                key={imgPath}
                className="overflow-hidden rounded-xl border border-zinc-800 bg-black"
              >
                <div className="border-b border-zinc-800 bg-zinc-900 px-2.5 py-1 font-mono text-[10px] text-zinc-400">
                  {imgPath}
                </div>
                <img
                  src={`/api/sessions/${sessionId}/preview/file/${imgPath}?t=${previewNonce}`}
                  alt={imgPath}
                  className="w-full object-contain"
                />
              </div>
            ))}

          {!htmlFile && pyFiles.length === 0 && imageFiles.length === 0 && (
            <div className="text-xs text-zinc-500">
              Create an <code className="text-zinc-300">index.html</code> web app or a Python Tkinter GUI script to preview it here.
            </div>
          )}
        </div>
      )}
    </aside>
  );
}
