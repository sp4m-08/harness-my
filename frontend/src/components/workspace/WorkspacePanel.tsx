import { useState } from "react";
import { FileCode2, Folder, GitCompareArrows, RefreshCw, Eye, EyeOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  ParticleAgent,
  type ParticleAgentState,
} from "@/components/ui/particle-agent";
import type { WorkspaceFileNode } from "@/lib/types";

interface WorkspacePanelProps {
  agentState: ParticleAgentState;
  agentLabel: string;
  files: WorkspaceFileNode[];
  selectedPath: string | null;
  fileContent: string;
  diffText: string;
  onSelectFile: (path: string) => void;
  onRefresh: () => void;
}

export function WorkspacePanel({
  agentState,
  agentLabel,
  files,
  selectedPath,
  fileContent,
  diffText,
  onSelectFile,
  onRefresh,
}: WorkspacePanelProps) {
  const [tab, setTab] = useState<"files" | "diff">("files");
  const [showAgent, setShowAgent] = useState(true);

  return (
    <aside className="flex h-full w-full flex-col border-l border-zinc-800 bg-zinc-950 lg:w-96">
      <div className="border-b border-zinc-800 p-3">
        <div className="mb-2 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <span className="text-xs font-semibold text-zinc-200">Agent Presence</span>
            <Badge variant="default" className="capitalize">
              {agentLabel}
            </Badge>
          </div>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setShowAgent((v) => !v)}
            title="Toggle ParticleAgent"
          >
            {showAgent ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          </Button>
        </div>

        {showAgent && (
          <div className="relative h-48 w-full overflow-hidden rounded-2xl border border-zinc-800 bg-black">
            <ParticleAgent state={agentState} className="absolute inset-0" />
            <div className="pointer-events-none absolute bottom-2 left-3 right-3 flex items-center justify-between text-[11px] text-zinc-400">
              <span>state: {agentState}</span>
              <span>WebGL ParticleAgent</span>
            </div>
          </div>
        )}
      </div>

      <div className="flex items-center justify-between border-b border-zinc-800 px-3 py-2">
        <div className="flex gap-1">
          <Button
            variant={tab === "files" ? "secondary" : "ghost"}
            size="sm"
            onClick={() => setTab("files")}
          >
            <FileCode2 className="h-3.5 w-3.5" />
            Files
          </Button>
          <Button
            variant={tab === "diff" ? "secondary" : "ghost"}
            size="sm"
            onClick={() => setTab("diff")}
          >
            <GitCompareArrows className="h-3.5 w-3.5" />
            Diff
          </Button>
        </div>
        <Button variant="ghost" size="sm" onClick={onRefresh} title="Refresh workspace">
          <RefreshCw className="h-3.5 w-3.5" />
        </Button>
      </div>

      {tab === "files" ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="max-h-48 overflow-y-auto border-b border-zinc-800 p-2">
            {files.length === 0 ? (
              <div className="px-2 py-3 text-xs text-zinc-500">Empty workspace</div>
            ) : (
              <ul className="space-y-0.5">
                {files.map((f) => (
                  <li key={f.path}>
                    <button
                      type="button"
                      disabled={f.is_dir}
                      onClick={() => onSelectFile(f.path)}
                      className={`flex w-full items-center gap-2 rounded-md px-2 py-1 text-left font-mono text-[11px] ${
                        selectedPath === f.path
                          ? "bg-zinc-800 text-white"
                          : "text-zinc-300 hover:bg-zinc-900"
                      } disabled:cursor-default disabled:text-zinc-500`}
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
            <div className="text-xs text-zinc-500">No uncommitted changes yet.</div>
          )}
        </div>
      )}
    </aside>
  );
}
