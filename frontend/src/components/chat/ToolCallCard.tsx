import { useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  FileText,
  FolderOpen,
  Loader2,
  Pencil,
  Search,
  Terminal,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { ToolCallItem } from "@/lib/types";

function iconForTool(name: string) {
  switch (name) {
    case "list_files":
      return FolderOpen;
    case "read_file":
      return FileText;
    case "search":
      return Search;
    case "write_file":
    case "edit_file":
      return Pencil;
    default:
      return Terminal;
  }
}

function statusVariant(
  status: string,
): "default" | "success" | "warning" | "destructive" {
  if (status === "completed" || status === "approved") return "success";
  if (status === "failed" || status === "rejected") return "destructive";
  if (status === "running" || status === "pending") return "warning";
  return "default";
}

function argSummary(name: string, rawArgs: unknown): string {
  let obj: Record<string, unknown> | null = null;
  if (typeof rawArgs === "string") {
    try {
      obj = JSON.parse(rawArgs) as Record<string, unknown>;
    } catch {
      return "";
    }
  } else if (rawArgs && typeof rawArgs === "object") {
    obj = rawArgs as Record<string, unknown>;
  }
  if (!obj) return "";
  if (name === "run_command" && typeof obj.command === "string") {
    return obj.command;
  }
  if (typeof obj.path === "string" && obj.path) return obj.path;
  if (typeof obj.query === "string" && obj.query) return obj.query;
  return "";
}

export function ToolCallCard({ item }: { item: ToolCallItem }) {
  const [open, setOpen] = useState(item.status === "failed");
  const Icon = iconForTool(item.tool_name);
  const summary = argSummary(item.tool_name, item.arguments);
  const argsText =
    typeof item.arguments === "string"
      ? item.arguments
      : JSON.stringify(item.arguments ?? {}, null, 2);

  return (
    <div className="overflow-hidden rounded-xl border border-zinc-800/90 bg-zinc-950/85 text-xs backdrop-blur-md">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between gap-2 px-3 py-1.5 text-left transition-colors hover:bg-zinc-900/80"
      >
        <div className="flex min-w-0 items-center gap-2">
          {open ? (
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-zinc-500" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5 shrink-0 text-zinc-500" />
          )}
          {item.status === "running" ? (
            <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-amber-400" />
          ) : (
            <Icon className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
          )}
          <span className="shrink-0 font-mono font-medium text-zinc-200">
            {item.tool_name}
          </span>
          {summary && (
            <span className="truncate font-mono text-[11px] text-zinc-500">
              {summary}
            </span>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <Badge variant="outline" className="text-[10px]">
            {item.permission_level}
          </Badge>
          {item.duration_ms ? (
            <span className="text-[10px] text-zinc-500">
              {item.duration_ms}ms
            </span>
          ) : null}
          <Badge variant={statusVariant(item.status)} className="text-[10px]">
            {item.status}
          </Badge>
        </div>
      </button>

      {open && (
        <div className="space-y-2 border-t border-zinc-800/80 px-3 py-2.5">
          <div>
            <div className="mb-1 text-[10px] uppercase tracking-wider text-zinc-500">
              Arguments
            </div>
            <pre className="max-h-36 overflow-auto rounded-lg bg-black/70 p-2 font-mono text-[11px] text-zinc-300">
              {argsText}
            </pre>
          </div>
          {item.output !== undefined && item.output !== "" && (
            <div>
              <div className="mb-1 flex items-center justify-between text-[10px] uppercase tracking-wider text-zinc-500">
                <span>Output</span>
                {item.is_truncated && (
                  <span className="text-amber-400">truncated</span>
                )}
              </div>
              <pre className="max-h-56 overflow-auto whitespace-pre-wrap rounded-lg bg-black/70 p-2 font-mono text-[11px] text-zinc-300">
                {item.output}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
