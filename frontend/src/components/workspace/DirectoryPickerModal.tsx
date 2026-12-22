import { useEffect, useState } from "react";
import { ArrowUp, Folder, FolderOpen, HardDrive, Loader2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import type { FSBrowseResult, FSInfo } from "@/lib/types";

interface DirectoryPickerModalProps {
  open: boolean;
  fsInfo: FSInfo | null;
  onClose: () => void;
  onSelectDirectory: (dirPath: string) => Promise<void> | void;
}

export function DirectoryPickerModal({
  open,
  fsInfo,
  onClose,
  onSelectDirectory,
}: DirectoryPickerModalProps) {
  const [browse, setBrowse] = useState<FSBrowseResult | null>(null);
  const [pathInput, setPathInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadPath = async (target?: string) => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.browseFS(target);
      setBrowse(res);
      setPathInput(res.current);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to browse directory");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open) {
      void loadPath(fsInfo?.user_workspaces_root);
    }
  }, [open, fsInfo?.user_workspaces_root]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  const handleNativePick = async () => {
    setError(null);
    try {
      const res = await api.pickDirectory();
      if (res.path) {
        setSubmitting(true);
        await onSelectDirectory(res.path);
        onClose();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Native folder picker failed");
    } finally {
      setSubmitting(false);
    }
  };

  const handleConfirm = async () => {
    const chosen = pathInput.trim() || browse?.current || "";
    if (!chosen) return;
    setSubmitting(true);
    setError(null);
    try {
      await onSelectDirectory(chosen);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to open folder");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      data-open={open}
      aria-hidden={!open}
      className="modal-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="modal-surface flex max-h-[85vh] w-full max-w-lg flex-col rounded-2xl border border-zinc-800 bg-zinc-950 p-5 shadow-2xl">
        <div className="mb-3 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <FolderOpen className="h-4 w-4 text-zinc-200" />
            <h2 className="text-sm font-semibold">Open Project Directory</h2>
          </div>
          <Button variant="ghost" size="icon" onClick={onClose}>
            <X className="h-4 w-4" />
          </Button>
        </div>

        <p className="mb-3 text-xs text-zinc-400">
          Pick any folder on your machine for a new session, or browse your per-user workspaces directory.
        </p>

        {fsInfo?.native_picker && (
          <Button
            type="button"
            variant="secondary"
            size="sm"
            className="mb-3 w-full justify-center"
            onClick={handleNativePick}
            disabled={submitting}
          >
            <HardDrive className="h-3.5 w-3.5" />
            Choose Folder with System Picker...
          </Button>
        )}

        <form
          onSubmit={(e) => {
            e.preventDefault();
            void loadPath(pathInput);
          }}
          className="mb-2 flex gap-1.5"
        >
          <Button
            type="button"
            variant="outline"
            size="icon"
            className="h-8 w-8 shrink-0"
            disabled={!browse?.parent || loading}
            onClick={() => browse?.parent && loadPath(browse.parent)}
            title="Parent directory"
          >
            <ArrowUp className="h-3.5 w-3.5" />
          </Button>
          <Input
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            placeholder="Enter directory path..."
            className="h-8 font-mono text-xs"
          />
          <Button type="submit" variant="outline" size="sm" className="h-8" disabled={loading}>
            Go
          </Button>
        </form>

        {browse?.shortcuts && browse.shortcuts.length > 0 && (
          <div className="mb-2 flex flex-wrap gap-1">
            {browse.shortcuts.map((sc) => (
              <button
                key={sc.path}
                type="button"
                onClick={() => void loadPath(sc.path)}
                className="rounded-md border border-zinc-800 bg-zinc-900/70 px-2 py-0.5 text-[11px] text-zinc-300 transition-colors hover:border-zinc-700 hover:bg-zinc-800"
              >
                {sc.label}
              </button>
            ))}
          </div>
        )}

        <div className="min-h-[180px] flex-1 overflow-y-auto rounded-xl border border-zinc-800 bg-zinc-900/40 p-1.5">
          {loading ? (
            <div className="flex h-32 items-center justify-center text-xs text-zinc-500">
              <Loader2 className="mr-2 h-3.5 w-3.5 animate-spin" />
              Loading directories...
            </div>
          ) : browse && browse.dirs.length > 0 ? (
            <ul className="space-y-0.5">
              {browse.dirs.map((d) => (
                <li key={d.path}>
                  <button
                    type="button"
                    onClick={() => void loadPath(d.path)}
                    className="interactive-item flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left font-mono text-xs text-zinc-200 hover:bg-zinc-800/80"
                  >
                    <Folder className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
                    <span className="truncate">{d.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          ) : (
            <div className="px-3 py-6 text-center text-xs text-zinc-500">
              No subdirectories here. You can open this directory as your workspace.
            </div>
          )}
        </div>

        {error && <div className="mt-2 text-xs text-red-400">{error}</div>}

        <div className="mt-4 flex items-center justify-end gap-2">
          <Button type="button" variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={handleConfirm}
            disabled={submitting || !(pathInput.trim() || browse?.current)}
          >
            {submitting ? "Opening..." : "Open Workspace Here"}
          </Button>
        </div>
      </div>
    </div>
  );
}
