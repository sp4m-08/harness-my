import { useEffect, useMemo, useRef, useState } from "react";
import {
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  ExternalLink,
  FileCode2,
  Folder,
  FolderOpen,
  GitCompareArrows,
  Loader2,
  Maximize2,
  Minimize2,
  Monitor,
  MonitorPlay,
  Play,
  RefreshCw,
  Smartphone,
  Tablet,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { WorkspaceFileNode } from "@/lib/types";

interface WorkspacePanelProps {
  open: boolean;
  sessionId: string | null;
  workspacePath?: string;
  files: WorkspaceFileNode[];
  selectedPath: string | null;
  fileContent: string;
  diffText: string;
  onSelectFile: (path: string) => void;
  onRefresh: () => void;
  onClose?: () => void;
}

interface TreeNode {
  name: string;
  path: string;
  isDir: boolean;
  children: TreeNode[];
}

function buildDirectoryTree(items: WorkspaceFileNode[]): TreeNode[] {
  const roots: TreeNode[] = [];
  const dirMap = new Map<string, TreeNode>();

  const ensureDir = (dirPath: string): TreeNode => {
    const existing = dirMap.get(dirPath);
    if (existing) return existing;
    const parts = dirPath.split("/");
    const name = parts[parts.length - 1];
    const node: TreeNode = { name, path: dirPath, isDir: true, children: [] };
    dirMap.set(dirPath, node);
    if (parts.length === 1) {
      roots.push(node);
    } else {
      const parentPath = parts.slice(0, -1).join("/");
      ensureDir(parentPath).children.push(node);
    }
    return node;
  };

  for (const item of items) {
    const clean = item.path.replace(/^\/+|\/+$/g, "");
    if (!clean) continue;
    if (item.is_dir) {
      ensureDir(clean);
    } else {
      const parts = clean.split("/");
      const name = parts[parts.length - 1];
      const fileNode: TreeNode = { name, path: clean, isDir: false, children: [] };
      if (parts.length === 1) {
        roots.push(fileNode);
      } else {
        const parentPath = parts.slice(0, -1).join("/");
        ensureDir(parentPath).children.push(fileNode);
      }
    }
  }

  const sortNodes = (list: TreeNode[]) => {
    list.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      return a.name.localeCompare(b.name);
    });
    for (const n of list) {
      if (n.isDir) sortNodes(n.children);
    }
  };
  sortNodes(roots);
  return roots;
}

export function WorkspacePanel({
  open,
  sessionId,
  workspacePath,
  files,
  selectedPath,
  fileContent,
  diffText,
  onSelectFile,
  onRefresh,
  onClose,
}: WorkspacePanelProps) {
  const [tab, setTab] = useState<"files" | "diff" | "preview">("files");
  const [drawerExpanded, setDrawerExpanded] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [viewport, setViewport] = useState<"full" | "tablet" | "mobile">("full");
  const [expandedDirs, setExpandedDirs] = useState<Record<string, boolean>>({});
  const [copiedPath, setCopiedPath] = useState(false);
  const [selectedHtml, setSelectedHtml] = useState("");
  const [selectedPy, setSelectedPy] = useState("");
  const [capturing, setCapturing] = useState(false);
  const [previewErr, setPreviewErr] = useState<string | null>(null);
  const [previewNonce, setPreviewNonce] = useState(0);
  const prevSessionRef = useRef<string | null>(null);
  const prevHtmlModsRef = useRef<Map<string, number>>(new Map());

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

  const fileTree = useMemo(
    () => buildDirectoryTree(visibleFiles),
    [visibleFiles],
  );

  const toggleDir = (dirPath: string) => {
    setExpandedDirs((prev) => ({
      ...prev,
      [dirPath]: !(prev[dirPath] ?? true),
    }));
  };

  const renderTree = (nodes: TreeNode[], depth = 0): React.ReactNode =>
    nodes.map((node) => {
      if (node.isDir) {
        const isOpen = expandedDirs[node.path] ?? depth === 0;
        return (
          <li key={node.path}>
            <button
              type="button"
              onClick={() => toggleDir(node.path)}
              style={{ paddingLeft: `${8 + depth * 12}px` }}
              className="interactive-item flex w-full items-center gap-1.5 rounded-md py-1 pr-2 text-left font-mono text-[11px] text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
            >
              {isOpen ? (
                <ChevronDown className="h-3 w-3 shrink-0 text-zinc-500" />
              ) : (
                <ChevronRight className="h-3 w-3 shrink-0 text-zinc-500" />
              )}
              {isOpen ? (
                <FolderOpen className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
              ) : (
                <Folder className="h-3.5 w-3.5 shrink-0 text-zinc-500" />
              )}
              <span className="truncate">{node.name}</span>
            </button>
            {isOpen && node.children.length > 0 && (
              <ul className="space-y-0.5">{renderTree(node.children, depth + 1)}</ul>
            )}
          </li>
        );
      }
      return (
        <li key={node.path}>
          <button
            type="button"
            onClick={() => onSelectFile(node.path)}
            style={{ paddingLeft: `${22 + depth * 12}px` }}
            className={cn(
              "interactive-item flex w-full items-center gap-1.5 rounded-md py-1 pr-2 text-left font-mono text-[11px]",
              selectedPath === node.path
                ? "bg-zinc-800 text-white"
                : "text-zinc-300 hover:bg-zinc-900",
            )}
          >
            <FileCode2 className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
            <span className="truncate">{node.name}</span>
          </button>
        </li>
      );
    });

  const htmlFiles = useMemo(
    () =>
      files
        .filter((f) => !f.is_dir && /\.html?$/i.test(f.path))
        .sort((a, b) => {
          const diff = (b.mod_time ?? 0) - (a.mod_time ?? 0);
          if (diff !== 0) return diff;
          if (a.path.toLowerCase() === "index.html") return -1;
          if (b.path.toLowerCase() === "index.html") return 1;
          return a.path.localeCompare(b.path);
        }),
    [files],
  );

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
    if (prevSessionRef.current !== sessionId) {
      prevSessionRef.current = sessionId;
      prevHtmlModsRef.current = new Map(
        htmlFiles.map((f) => [f.path, f.mod_time ?? 0]),
      );
      setSelectedHtml(htmlFiles[0]?.path ?? "");
      setPreviewNonce(Date.now());
      return;
    }

    if (htmlFiles.length === 0) {
      prevHtmlModsRef.current = new Map();
      setSelectedHtml("");
      return;
    }

    const prevMap = prevHtmlModsRef.current;
    // Prefer any HTML file that was just created or updated since the last refresh.
    const updated = htmlFiles.find((f) => {
      const prevMod = prevMap.get(f.path);
      return prevMod === undefined || (f.mod_time ?? 0) > prevMod;
    });

    prevHtmlModsRef.current = new Map(
      htmlFiles.map((f) => [f.path, f.mod_time ?? 0]),
    );

    if (updated) {
      setSelectedHtml(updated.path);
      setPreviewNonce(Date.now());
      return;
    }

    if (!selectedHtml || !htmlFiles.some((f) => f.path === selectedHtml)) {
      setSelectedHtml(htmlFiles[0].path);
    }
  }, [sessionId, htmlFiles, selectedHtml]);

  useEffect(() => {
    if (selectedPath && /\.html?$/i.test(selectedPath)) {
      setSelectedHtml(selectedPath);
    }
  }, [selectedPath]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setFullscreen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [fullscreen]);

  useEffect(() => {
    if (!selectedHtml) setFullscreen(false);
  }, [selectedHtml]);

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
  const previewSrc =
    sessionId && selectedHtml
      ? `/api/sessions/${sessionId}/preview/file/${selectedHtml}?t=${previewNonce}`
      : "";

  return (
    <>
    <aside
      aria-hidden={!open}
      className={cn(
        "drawer-panel absolute inset-y-0 right-0 z-30 flex flex-col border-l border-zinc-800/90 bg-zinc-950/92 shadow-2xl backdrop-blur-xl transition-[transform,opacity,width] duration-250 ease-[var(--ease-drawer)]",
        drawerExpanded
          ? "w-[min(96vw,960px)] sm:w-[min(70vw,960px)]"
          : "w-[min(92vw,340px)] sm:w-80",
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

        <div className="flex items-center gap-0.5">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setDrawerExpanded((v) => !v)}
            title={drawerExpanded ? "Collapse panel width" : "Expand panel width"}
            aria-label={drawerExpanded ? "Collapse panel width" : "Expand panel width"}
          >
            {drawerExpanded ? (
              <Minimize2 className="h-3.5 w-3.5" />
            ) : (
              <Maximize2 className="h-3.5 w-3.5" />
            )}
          </Button>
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
          {onClose && (
            <Button
              variant="ghost"
              size="sm"
              className="md:hidden"
              onClick={onClose}
              title="Close workspace panel"
              aria-label="Close workspace panel"
            >
              <X className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      </div>

      {tab === "files" ? (
        <div className="flex min-h-0 flex-1 flex-col">
          {workspacePath && (
            <div className="flex items-center justify-between gap-1.5 border-b border-zinc-800/80 bg-zinc-900/40 px-2.5 py-1.5">
              <div className="flex min-w-0 items-center gap-1.5" title={workspacePath}>
                <FolderOpen className="h-3 w-3 shrink-0 text-zinc-400" />
                <span className="truncate font-mono text-[10px] text-zinc-400">
                  {workspacePath}
                </span>
              </div>
              <button
                type="button"
                onClick={() => {
                  void navigator.clipboard?.writeText(workspacePath);
                  setCopiedPath(true);
                  window.setTimeout(() => setCopiedPath(false), 1500);
                }}
                title="Copy directory path"
                className="shrink-0 rounded p-0.5 text-zinc-500 transition-colors hover:bg-zinc-800 hover:text-zinc-200"
              >
                {copiedPath ? (
                  <Check className="h-3 w-3 text-emerald-400" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
              </button>
            </div>
          )}
          <div className="max-h-60 overflow-y-auto border-b border-zinc-800/80 p-2">
            {fileTree.length === 0 ? (
              <div className="px-2 py-3 text-xs text-zinc-500">
                Empty workspace
              </div>
            ) : (
              <ul className="space-y-0.5">{renderTree(fileTree)}</ul>
            )}
          </div>
          <div className="min-h-0 flex-1 overflow-auto p-3">
            {selectedPath ? (
              <>
                <div className="mb-2 flex items-center justify-between gap-2">
                  <div className="truncate font-mono text-[11px] text-zinc-400">
                    {selectedPath}
                  </div>
                  {/\.html?$/i.test(selectedPath) && (
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedHtml(selectedPath);
                        setPreviewNonce(Date.now());
                        setTab("preview");
                      }}
                      className="inline-flex shrink-0 items-center gap-1 rounded border border-zinc-700 bg-zinc-900 px-1.5 py-0.5 text-[10px] text-zinc-200 hover:bg-zinc-800"
                    >
                      <MonitorPlay className="h-3 w-3" />
                      Preview
                    </button>
                  )}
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
          {sessionId && selectedHtml && (
            <div className="flex min-h-[280px] flex-1 flex-col overflow-hidden rounded-xl border border-zinc-800 bg-white">
              <div className="flex items-center justify-between gap-1.5 border-b border-zinc-800 bg-zinc-900 px-2.5 py-1 text-[10px] text-zinc-400">
                {htmlFiles.length > 1 ? (
                  <select
                    aria-label="HTML preview file"
                    value={selectedHtml}
                    onChange={(e) => {
                      setSelectedHtml(e.target.value);
                      setPreviewNonce(Date.now());
                    }}
                    className="h-6 min-w-0 flex-1 rounded border border-zinc-700 bg-zinc-950 px-1.5 font-mono text-[11px] text-zinc-200"
                  >
                    {htmlFiles.map((f) => (
                      <option key={f.path} value={f.path}>
                        {f.path}
                      </option>
                    ))}
                  </select>
                ) : (
                  <span className="truncate font-mono text-zinc-300">{selectedHtml}</span>
                )}
                <div className="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    onClick={() => setFullscreen(true)}
                    title="Open full-screen preview"
                    aria-label="Open full-screen preview"
                    className="inline-flex h-6 w-6 items-center justify-center rounded border border-zinc-700/80 bg-zinc-950 text-zinc-300 transition-colors hover:bg-zinc-800 hover:text-white"
                  >
                    <Maximize2 className="h-3 w-3" />
                  </button>
                  <a
                    href={previewSrc}
                    target="_blank"
                    rel="noopener noreferrer"
                    title="Open preview in new tab"
                    aria-label="Open preview in new tab"
                    className="inline-flex h-6 w-6 items-center justify-center rounded border border-zinc-700/80 bg-zinc-950 text-zinc-300 transition-colors hover:bg-zinc-800 hover:text-white"
                  >
                    <ExternalLink className="h-3 w-3" />
                  </a>
                </div>
              </div>
              <iframe
                key={`${sessionId}:${selectedHtml}:${previewNonce}`}
                title="Workspace HTML Preview"
                sandbox="allow-scripts"
                src={previewSrc}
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

          {!selectedHtml && pyFiles.length === 0 && imageFiles.length === 0 && (
            <div className="text-xs text-zinc-500">
              Create an <code className="text-zinc-300">index.html</code> web app or a Python Tkinter GUI script to preview it here.
            </div>
          )}
        </div>
      )}
    </aside>

    {sessionId && selectedHtml && (
      <div
        data-open={fullscreen}
        aria-hidden={!fullscreen}
        className="modal-backdrop fixed inset-0 z-50 flex flex-col bg-black/85 p-3 backdrop-blur-md sm:p-5"
        onMouseDown={(e) => {
          if (e.target === e.currentTarget) setFullscreen(false);
        }}
      >
        <div className="modal-surface flex h-full w-full flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-950 shadow-2xl">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-3 py-2">
            <div className="flex min-w-0 items-center gap-2">
              <MonitorPlay className="h-4 w-4 shrink-0 text-zinc-300" />
              {htmlFiles.length > 1 ? (
                <select
                  aria-label="Full-screen HTML preview file"
                  value={selectedHtml}
                  onChange={(e) => {
                    setSelectedHtml(e.target.value);
                    setPreviewNonce(Date.now());
                  }}
                  className="h-7 rounded-md border border-zinc-700 bg-zinc-950 px-2 font-mono text-xs text-zinc-100"
                >
                  {htmlFiles.map((f) => (
                    <option key={f.path} value={f.path}>
                      {f.path}
                    </option>
                  ))}
                </select>
              ) : (
                <span className="truncate font-mono text-xs text-zinc-100">
                  {selectedHtml}
                </span>
              )}
              <span className="hidden text-[11px] text-zinc-500 sm:inline">
                sandboxed iframe
              </span>
            </div>

            <div className="flex items-center gap-1.5">
              <div className="hidden items-center rounded-lg border border-zinc-800 bg-zinc-950 p-0.5 sm:flex">
                <button
                  type="button"
                  onClick={() => setViewport("full")}
                  title="Desktop (100%)"
                  className={cn(
                    "inline-flex items-center gap-1 rounded px-2 py-1 text-[11px] transition-colors",
                    viewport === "full"
                      ? "bg-zinc-800 text-white"
                      : "text-zinc-400 hover:text-zinc-200",
                  )}
                >
                  <Monitor className="h-3 w-3" />
                  Desktop
                </button>
                <button
                  type="button"
                  onClick={() => setViewport("tablet")}
                  title="Tablet (768px)"
                  className={cn(
                    "inline-flex items-center gap-1 rounded px-2 py-1 text-[11px] transition-colors",
                    viewport === "tablet"
                      ? "bg-zinc-800 text-white"
                      : "text-zinc-400 hover:text-zinc-200",
                  )}
                >
                  <Tablet className="h-3 w-3" />
                  Tablet
                </button>
                <button
                  type="button"
                  onClick={() => setViewport("mobile")}
                  title="Mobile (390px)"
                  className={cn(
                    "inline-flex items-center gap-1 rounded px-2 py-1 text-[11px] transition-colors",
                    viewport === "mobile"
                      ? "bg-zinc-800 text-white"
                      : "text-zinc-400 hover:text-zinc-200",
                  )}
                >
                  <Smartphone className="h-3 w-3" />
                  Mobile
                </button>
              </div>

              <Button
                variant="ghost"
                size="sm"
                onClick={() => setPreviewNonce(Date.now())}
                title="Reload preview"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </Button>
              <a
                href={previewSrc}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex h-8 items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 text-xs text-zinc-200 transition-colors hover:bg-zinc-800"
              >
                <ExternalLink className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">Open tab</span>
              </a>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Close full-screen preview"
                onClick={() => setFullscreen(false)}
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
          </div>

          <div className="flex min-h-0 flex-1 items-center justify-center overflow-auto bg-zinc-950 p-2 sm:p-4">
            {fullscreen && (
              <iframe
                key={`full:${sessionId}:${selectedHtml}:${previewNonce}`}
                title="Full-Screen Workspace HTML Preview"
                sandbox="allow-scripts"
                src={previewSrc}
                className={cn(
                  "h-full rounded-lg border border-zinc-800 bg-white shadow-2xl transition-[width] duration-200 ease-[var(--ease-out)]",
                  viewport === "full"
                    ? "w-full"
                    : viewport === "tablet"
                      ? "w-[768px] max-w-full"
                      : "w-[390px] max-w-full",
                )}
              />
            )}
          </div>
        </div>
      </div>
    )}
    </>
  );
}
