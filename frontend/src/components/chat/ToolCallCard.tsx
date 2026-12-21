import { useState } from "react";
import { ChevronDown, ChevronRight, Terminal, FileText, Pencil, Search, FolderOpen } from "lucide-react";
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

function statusVariant(status: string): "default" | "success" | "warning" | "destructive" {
  if (status === "completed" || status === "approved") return "success";
  if (status === "failed" || status === "rejected") return "destructive";
  if (status === "running" || status === "pending") return "warning";
  return "default";
}

export function ToolCallCard({ item }: { item: ToolCallItem }) {
  const [open, setOpen] = useState(false);
  const Icon = iconForTool(item.tool_name);
  const argsText =
    typeof item.arguments === "string"
      ? item.arguments
      : JSON.stringify(item.arguments ?? {}, null, 2);

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/70 text-xs">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left hover:bg-zinc-800/40"
      >
        <div className="flex min-w-0 items-center gap-2">
          {open ? (
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
          )}
          <Icon className="h-3.5 w-3.5 shrink-0 text-zinc-300" />
          <span className="truncate font-mono font-medium text-zinc-100">
            {item.tool_name}
          </span>
          <Badge variant="outline" className="text-[10px]">
            {item.permission_level}
          </Badge>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {item.duration_ms ? (
            <span className="text-[11px] text-zinc-500">{item.duration_ms}ms</span>
          ) : null}
          <Badge variant={statusVariant(item.status)}>{item.status}</Badge>
        </div>
      </button>

      {open && (
        <div className="space-y-2 border-t border-zinc-800 px-3 py-2.5">
          <div>
            <div className="mb-1 text-[10px] uppercase tracking-wider text-zinc-500">
              Arguments
            </div>
            <pre className="max-h-36 overflow-auto rounded-lg bg-zinc-950 p-2 font-mono text-[11px] text-zinc-300">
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
              <pre className="max-h-56 overflow-auto whitespace-pre-wrap rounded-lg bg-zinc-950 p-2 font-mono text-[11px] text-zinc-300">
                {item.output}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
