import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowRight,
  Bot,
  Brain,
  Check,
  Copy,
  Download,
  ExternalLink,
  EyeOff,
  FolderOpen,
  KeyRound,
  LogOut,
  MessageSquare,
  Mic,
  MicOff,
  PanelLeftClose,
  PanelLeftOpen,
  PanelRightClose,
  PanelRightOpen,
  Plus,
  Send,
  ShieldCheck,
  Sparkles,
  Square,
  Trash2,
  Volume2,
  VolumeX,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownSelect,
  type DropdownGroup,
} from "@/components/ui/dropdown-select";
import { Input } from "@/components/ui/input";
import {
  ParticleAgent,
  type ParticleAgentState,
} from "@/components/ui/particle-agent";
import { ToolCallCard } from "@/components/chat/ToolCallCard";
const MarkdownMessage = lazy(() =>
  import("@/components/chat/MarkdownMessage").then((m) => ({
    default: m.MarkdownMessage,
  })),
);
const WorkspacePanel = lazy(() =>
  import("@/components/workspace/WorkspacePanel").then((m) => ({
    default: m.WorkspacePanel,
  })),
);
const DirectoryPickerModal = lazy(() =>
  import("@/components/workspace/DirectoryPickerModal").then((m) => ({
    default: m.DirectoryPickerModal,
  })),
);
const ApiKeyModal = lazy(() =>
  import("@/components/session/ApiKeyModal").then((m) => ({
    default: m.ApiKeyModal,
  })),
);
import { useVoiceMode } from "@/hooks/useVoiceMode";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type {
  APIKeyMeta,
  ApprovalItem,
  FSInfo,
  Registry,
  Session,
  StoredMessage,
  ToolCallItem,
  UsageTotals,
  User,
  WorkspaceFileNode,
} from "@/lib/types";

function formatTokens(n: number): string {
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

const STARTER_PROMPTS = [
  "Inspect the workspace files and summarize what's here",
  "Build a Python CLI app with unit tests and run it in the sandbox",
  "Create an HTML/JS interactive calculator and inspect it",
];

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [localMode, setLocalMode] = useState(false);
  const [authChecked, setAuthChecked] = useState(false);
  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [localModalOpen, setLocalModalOpen] = useState(false);
  const [desktopAvailable, setDesktopAvailable] = useState(false);
  const [copiedCloneCmd, setCopiedCloneCmd] = useState(false);
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [authError, setAuthError] = useState<string | null>(null);

  const [registry, setRegistry] = useState<Registry | null>(null);
  const [keys, setKeys] = useState<APIKeyMeta[]>([]);
  const [fetchedModels, setFetchedModels] = useState<Record<string, string[]>>({});
  const [fsInfo, setFsInfo] = useState<FSInfo | null>(null);
  const [keysModalOpen, setKeysModalOpen] = useState(false);
  const [dirPickerOpen, setDirPickerOpen] = useState(false);
  const [tierFilter, setTierFilter] = useState<"all" | "free" | "paid">("all");
  const [showSessionsPanel, setShowSessionsPanel] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth >= 1024 : true,
  );
  const [showWorkspacePanel, setShowWorkspacePanel] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth >= 768 : false,
  );
  const [showChatOverlay, setShowChatOverlay] = useState(false);
  const [showJumpToBottom, setShowJumpToBottom] = useState(false);

  const [sessions, setSessions] = useState<Session[]>([]);
  const [activeId, setActiveId] = useState<string | null>(() =>
    localStorage.getItem("activeSessionId"),
  );
  const [activeSession, setActiveSession] = useState<Session | null>(null);
  const [messages, setMessages] = useState<StoredMessage[]>([]);
  const [toolCalls, setToolCalls] = useState<ToolCallItem[]>([]);
  const [approvals, setApprovals] = useState<ApprovalItem[]>([]);
  const [usage, setUsage] = useState<UsageTotals>({
    prompt_tokens: 0,
    completion_tokens: 0,
    reasoning_tokens: 0,
    total_tokens: 0,
  });

  const [streamText, setStreamText] = useState("");
  const [streamReasoning, setStreamReasoning] = useState("");
  const [promptInput, setPromptInput] = useState("");
  const [errorBanner, setErrorBanner] = useState<string | null>(null);
  const [agentVisualState, setAgentVisualState] =
    useState<ParticleAgentState>("idle");

  const [files, setFiles] = useState<WorkspaceFileNode[]>([]);
  const [selectedPath, setSelectedPath] = useState<string | null>(null);
  const [fileContent, setFileContent] = useState("");
  const [diffText, setDiffText] = useState("");

  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const chatEndRef = useRef<HTMLDivElement>(null);
  const stickToBottomRef = useRef(true);
  const speakRef = useRef<(text: string) => void>(() => {});

  const scrollToBottom = useCallback((behavior: ScrollBehavior = "smooth") => {
    chatEndRef.current?.scrollIntoView({ behavior });
  }, []);

  const refreshMeta = useCallback(async () => {
    const [reg, sessRes, keysRes, fsRes] = await Promise.all([
      api.getRegistry(),
      api.listSessions(),
      api.listKeys(),
      api.fsInfo().catch(() => null),
    ]);
    setRegistry(reg);
    setSessions(sessRes.sessions);
    setKeys(keysRes.keys);
    if (fsRes) setFsInfo(fsRes);
    return sessRes.sessions;
  }, []);

  useEffect(() => {
    api
      .me()
      .then(async (res) => {
        setUser(res.user);
        setLocalMode(Boolean(res.local_mode));
        const list = await refreshMeta();
        setActiveId((prev) => prev || list[0]?.id || null);
      })
      .catch(() => {
        setUser(null);
      })
      .finally(() => setAuthChecked(true));
  }, [refreshMeta]);

  const loadWorkspace = useCallback(async (sessionId: string) => {
    try {
      const [fRes, dRes] = await Promise.all([
        api.listFiles(sessionId),
        api.getDiff(sessionId),
      ]);
      setFiles(fRes.files);
      setDiffText(dRes.diff);
    } catch {
      // ignore if workspace hasn't been created yet
    }
  }, []);

  const loadSessionDetail = useCallback(
    async (sessionId: string) => {
      const detail = await api.getSession(sessionId);
      setActiveSession(detail.session);
      setMessages(detail.messages);
      setToolCalls(detail.tool_calls);
      setApprovals(detail.approvals);
      setUsage(detail.usage);
      setStreamText("");
      setStreamReasoning("");
      setSelectedPath(null);
      setFileContent("");
      await loadWorkspace(sessionId);
    },
    [loadWorkspace],
  );

  useEffect(() => {
    if (!user || !activeId) {
      setActiveSession(null);
      return;
    }
    localStorage.setItem("activeSessionId", activeId);
    stickToBottomRef.current = true;
    loadSessionDetail(activeId).catch((err) =>
      setErrorBanner(
        err instanceof Error ? err.message : "Failed to load session",
      ),
    );
  }, [user, activeId, loadSessionDetail]);

  // Subscribe to SSE events for the active session.
  useEffect(() => {
    if (!user || !activeId) return;
    const es = new EventSource(`/api/sessions/${activeId}/events`, {
      withCredentials: true,
    });

    const onEvent = (type: string, fn: (data: any) => void) => {
      es.addEventListener(type, (e: MessageEvent) => {
        try {
          fn(JSON.parse(e.data));
        } catch {
          // ignore malformed payload
        }
      });
    };

    onEvent("session.status", (d) => {
      setActiveSession((prev) => (prev ? { ...prev, status: d.status } : prev));
      if (d.status === "running") setAgentVisualState("thinking");
      else if (d.status === "awaiting_approval") setAgentVisualState("review");
      else if (d.status === "stopped") setAgentVisualState("asleep");
      else if (d.status === "error") setAgentVisualState("error");
      else setAgentVisualState("idle");
    });

    onEvent("message.started", () => {
      setStreamText("");
      setStreamReasoning("");
      setAgentVisualState("thinking");
    });

    onEvent("reasoning.delta", (d) => {
      setStreamReasoning((prev) => prev + (d.delta || ""));
      setAgentVisualState("thinking");
    });

    onEvent("message.delta", (d) => {
      setStreamText((prev) => prev + (d.delta || ""));
      setAgentVisualState("streaming");
    });

    onEvent("message.completed", () => {
      // Keep streamed text visible cleanly until final done/refresh or next step.
    });

    onEvent("tool.call_started", (d) => {
      const name = d.name as string;
      if (name === "read_file" || name === "list_files") {
        setAgentVisualState("reading");
      } else if (name === "search") {
        setAgentVisualState("research");
      } else {
        setAgentVisualState("analyse");
      }

      setToolCalls((prev) => [
        ...prev,
        {
          id: d.call_id,
          call_id: d.call_id,
          tool_name: name,
          arguments: d.arguments,
          permission_level: d.permission,
          status: "running",
        },
      ]);
    });

    onEvent("tool.call_completed", (d) => {
      setToolCalls((prev) =>
        prev.map((tc) =>
          tc.call_id === d.call_id
            ? {
                ...tc,
                status: d.status,
                output: d.output,
                is_truncated: d.is_truncated,
                duration_ms: d.duration_ms,
              }
            : tc,
        ),
      );
    });

    onEvent("approval.required", (d) => {
      setAgentVisualState("review");
      setApprovals((prev) => [
        ...prev,
        {
          id: d.approval_id,
          approval_type: d.approval_type,
          payload: d,
          decision: "pending",
        },
      ]);
    });

    onEvent("approval.resolved", (d) => {
      setApprovals((prev) =>
        prev.map((a) =>
          a.id === d.approval_id ? { ...a, decision: d.decision } : a,
        ),
      );
      setAgentVisualState("thinking");
    });

    onEvent("usage.updated", (d) => {
      setUsage((prev) => ({
        prompt_tokens: d.prompt_tokens ?? prev.prompt_tokens,
        completion_tokens: prev.completion_tokens + (d.completion_tokens || 0),
        reasoning_tokens: prev.reasoning_tokens + (d.reasoning_tokens || 0),
        total_tokens: prev.total_tokens + (d.total_tokens || 0),
        saved_tokens: d.saved_tokens ?? prev.saved_tokens,
        context_pct: d.context_pct,
      }));
    });

    onEvent("workspace.changed", () => {
      loadWorkspace(activeId).catch(() => {});
    });

    onEvent("error", (d) => {
      setErrorBanner(d.message || "Agent error");
      if (!d.retryable) {
        setAgentVisualState("error");
        setActiveSession((prev) =>
          prev ? { ...prev, status: "error" } : prev,
        );
      }
    });

    onEvent("done", () => {
      api
        .getSession(activeId)
        .then((detail) => {
          setActiveSession(detail.session);
          setMessages(detail.messages);
          setToolCalls(detail.tool_calls);
          setApprovals(detail.approvals);
          setUsage(detail.usage);
          setStreamText("");
          setStreamReasoning("");
          loadWorkspace(activeId).catch(() => {});
          const lastAssistant = [...detail.messages]
            .reverse()
            .find((m) => m.role === "assistant" && m.content.trim());
          if (lastAssistant) {
            speakRef.current(lastAssistant.content);
          }
        })
        .catch(() => {});
      refreshMeta().catch(() => {});
    });

    return () => es.close();
  }, [user, activeId, loadWorkspace, refreshMeta]);

  useEffect(() => {
    if (stickToBottomRef.current) {
      scrollToBottom("smooth");
    }
  }, [messages, streamText, toolCalls, approvals, scrollToBottom]);

  const activeModelSpec = useMemo(() => {
    if (!registry || !activeSession) return null;
    return (
      registry.models.find(
        (m) =>
          m.id === activeSession.model_id &&
          m.provider === activeSession.provider,
      ) ?? null
    );
  }, [registry, activeSession]);

  const freeModels = useMemo(
    () =>
      (registry?.models ?? []).filter(
        (m) => m.tier === "free" || m.id.endsWith(":free"),
      ),
    [registry],
  );
  const paidModels = useMemo(
    () =>
      (registry?.models ?? []).filter(
        (m) => m.tier !== "free" && !m.id.endsWith(":free"),
      ),
    [registry],
  );

  // Build chronological timeline: attach persisted tool_calls to the assistant message that requested them.
  const timeline = useMemo(() => {
    const byCallId = new Map<string, ToolCallItem>();
    for (const tc of toolCalls) {
      byCallId.set(tc.call_id, tc);
    }
    const matchedCallIds = new Set<string>();

    const entries = messages
      .filter((m) => m.role === "user" || m.role === "assistant")
      .map((m) => {
        const attached: ToolCallItem[] = [];
        for (const ref of m.tool_calls ?? []) {
          matchedCallIds.add(ref.id);
          const found = byCallId.get(ref.id);
          if (found) {
            attached.push(found);
          } else {
            attached.push({
              id: ref.id,
              call_id: ref.id,
              tool_name: ref.name,
              arguments: ref.arguments,
              permission_level: "tool",
              status: "completed",
            });
          }
        }
        return { msg: m, tools: attached };
      })
      .filter(
        ({ msg, tools }) =>
          msg.role === "user" ||
          msg.content.trim() !== "" ||
          (msg.reasoning_content?.trim() ?? "") !== "" ||
          tools.length > 0,
      );

    const liveTools = toolCalls.filter((tc) => !matchedCallIds.has(tc.call_id));
    return { entries, liveTools };
  }, [messages, toolCalls]);

  const handleAuth = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthError(null);
    try {
      const res =
        authMode === "register"
          ? await api.register(email, password)
          : await api.login(email, password);
      setUser(res.user);
      setAuthModalOpen(false);
      const list = await refreshMeta();
      setActiveId(list[0]?.id || null);
    } catch (err) {
      setAuthError(
        err instanceof Error ? err.message : "Authentication failed",
      );
    }
  };

  const createSessionInDir = async (workspacePath?: string) => {
    const preferredPool =
      tierFilter === "paid"
        ? paidModels
        : tierFilter === "free"
          ? freeModels
          : freeModels.length > 0
            ? freeModels
            : (registry?.models ?? []);
    const defaultModel = preferredPool[0] ?? registry?.models[0];
    const folderLabel = workspacePath
      ? workspacePath.split(/[/\\]/).filter(Boolean).pop() || "Workspace"
      : `Session ${sessions.length + 1}`;
    const res = await api.createSession({
      title: folderLabel,
      provider: defaultModel?.provider ?? "openrouter",
      model_id: defaultModel?.id ?? "google/gemma-4-31b-it:free",
      mode: "action",
      ponytail_level: "full",
      auto_approve: false,
      workspace_path: workspacePath,
    });
    await refreshMeta();
    setActiveId(res.session.id);
  };

  const handleNewSession = () => createSessionInDir();

  const handleDeleteSession = async (id: string) => {
    await api.deleteSession(id);
    const list = await refreshMeta();
    if (activeId === id) {
      const next = list[0]?.id || null;
      setActiveId(next);
      if (!next) localStorage.removeItem("activeSessionId");
    }
  };

  const updateSettings = async (patch: Partial<Session>) => {
    if (!activeSession) return;
    const res = await api.updateSession(activeSession.id, patch);
    setActiveSession(res.session);
    setSessions((prev) =>
      prev.map((s) => (s.id === res.session.id ? res.session : s)),
    );
  };

  const handleTierSwitch = (nextTier: "all" | "free" | "paid") => {
    setTierFilter(nextTier);
    if (!activeSession || nextTier === "all") return;
    const pool = nextTier === "free" ? freeModels : paidModels;
    const alreadyInTier = pool.some(
      (m) =>
        m.id === activeSession.model_id &&
        m.provider === activeSession.provider,
    );
    if (!alreadyInTier && pool.length > 0) {
      updateSettings({
        provider: pool[0].provider,
        model_id: pool[0].id,
        reasoning_effort: "",
      }).catch(() => {});
    }
  };

  const sendPromptText = useCallback(
    async (raw: string) => {
      const text = raw.trim();
      if (!activeSession || !text) return;
      setErrorBanner(null);
      stickToBottomRef.current = true;
      setPromptInput("");
      setMessages((prev) => [
        ...prev,
        {
          id: `local_${Date.now()}`,
          session_id: activeSession.id,
          seq: prev.length + 1,
          role: "user",
          content: text,
          created_at: new Date().toISOString(),
        },
      ]);
      try {
        await api.sendMessage(activeSession.id, text);
      } catch (err) {
        setErrorBanner(err instanceof Error ? err.message : "Failed to send");
      }
    },
    [activeSession],
  );

  const handleSend = async (e: React.FormEvent) => {
    e.preventDefault();
    await sendPromptText(promptInput);
  };

  const handleSelectFile = async (path: string) => {
    if (!activeSession) return;
    setSelectedPath(path);
    if (/\.(png|jpe?g|webp|gif|svg)$/i.test(path)) {
      setFileContent("");
      return;
    }
    const res = await api.readFile(activeSession.id, path);
    setFileContent(res.content);
  };

  const isRunning =
    activeSession?.status === "running" ||
    activeSession?.status === "awaiting_approval";

  const voice = useVoiceMode({
    paused: !activeSession || isRunning,
    onInterimTranscript: (text) => setPromptInput(text),
    onFinalTranscript: (text) => {
      void sendPromptText(text);
    },
    onError: (msg) => setErrorBanner(msg),
  });
  speakRef.current = voice.speak;

  const derivedParticleState: ParticleAgentState = voice.isSpeaking
    ? "speaking"
    : isRunning
      ? agentVisualState
      : voice.active || promptInput.trim().length > 0
        ? "listening"
        : agentVisualState;

  useEffect(() => {
    if (!authModalOpen && !localModalOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setAuthModalOpen(false);
        setLocalModalOpen(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [authModalOpen, localModalOpen]);

  useEffect(() => {
    if (!localModalOpen) return;
    fetch("/api/health")
      .then((r) => r.json())
      .then((d) => setDesktopAvailable(Boolean(d?.desktop_download)))
      .catch(() => setDesktopAvailable(false));
  }, [localModalOpen]);

  if (!authChecked) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-zinc-950 text-xs text-zinc-400">
        Loading harness...
      </div>
    );
  }

  if (!user) {
    const buildCmd =
      "git clone https://github.com/sp4m-08/harness-my.git && cd harness-my && npm install && npm run build:desktop";
    return (
      <div className="relative flex min-h-dvh w-full flex-col items-center justify-between overflow-hidden bg-black px-4 pb-[max(2rem,env(safe-area-inset-bottom))] pt-4">
        <div className="relative min-h-0 w-full flex-1">
          <ParticleAgent state="idle" className="absolute inset-0" />
        </div>

        <div className="relative z-20 flex flex-wrap items-center justify-center gap-3 pt-2">
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              setAuthError(null);
              setAuthModalOpen(true);
            }}
            className="h-10 rounded-full border-zinc-800/90 bg-zinc-950/80 px-5 text-xs font-medium text-zinc-100 shadow-lg backdrop-blur-md hover:border-zinc-700 hover:bg-zinc-900"
          >
            Login / Sign up
          </Button>
          <Button
            type="button"
            onClick={() => setLocalModalOpen(true)}
            className="h-10 rounded-full bg-white px-5 text-xs font-medium text-zinc-950 shadow-lg transition-colors hover:bg-zinc-200"
          >
            Try it locally
            <ArrowRight className="h-3.5 w-3.5" />
          </Button>
        </div>

        <div
          data-open={authModalOpen}
          aria-hidden={!authModalOpen}
          className="modal-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setAuthModalOpen(false);
          }}
        >
          <div className="modal-surface w-full max-w-sm rounded-2xl border border-zinc-800/90 bg-zinc-950/95 p-6 shadow-2xl">
            <div className="mb-4 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Bot className="h-5 w-5 text-zinc-100" />
                <h1 className="text-base font-semibold">Custom Agent Harness</h1>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Close authentication modal"
                onClick={() => setAuthModalOpen(false)}
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
            <p className="mb-4 text-xs text-zinc-400">
              Isolated coding workspaces with modes, approvals, and encrypted BYOK keys.
            </p>
            <form onSubmit={handleAuth} className="space-y-3">
              <Input
                type="email"
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                autoFocus={authModalOpen}
              />
              <Input
                type="password"
                placeholder="Password (min 8 characters)"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                minLength={8}
              />
              {authError && <div className="text-xs text-red-400">{authError}</div>}
              <Button type="submit" className="w-full">
                {authMode === "login" ? "Sign In" : "Create Account"}
              </Button>
            </form>
            <button
              type="button"
              onClick={() =>
                setAuthMode((m) => (m === "login" ? "register" : "login"))
              }
              className="mt-4 w-full text-center text-xs text-zinc-400 hover:text-zinc-200"
            >
              {authMode === "login"
                ? "Need an account? Register"
                : "Already have an account? Sign in"}
            </button>
          </div>
        </div>

        <div
          data-open={localModalOpen}
          aria-hidden={!localModalOpen}
          className="modal-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setLocalModalOpen(false);
          }}
        >
          <div className="modal-surface w-full max-w-md rounded-2xl border border-zinc-800/90 bg-zinc-950/95 p-6 shadow-2xl">
            <div className="mb-3 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Bot className="h-5 w-5 text-zinc-100" />
                <h2 className="text-base font-semibold">Run Agent Harness Locally</h2>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Close local download modal"
                onClick={() => setLocalModalOpen(false)}
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
            <p className="mb-4 text-xs leading-relaxed text-zinc-400">
              Run completely offline with embedded SQLite, zero sign-up required, per-user workspace directories, and Docker or native shell execution.
            </p>

            <div className="space-y-2.5">
              {desktopAvailable && (
                <a
                  href="/api/download/desktop"
                  download="AgentHarness.exe"
                  className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-white px-4 text-xs font-medium text-zinc-950 transition-colors hover:bg-zinc-200"
                >
                  <Download className="h-4 w-4" />
                  Download AgentHarness.exe (Windows)
                </a>
              )}
              <a
                href="https://github.com/sp4m-08/harness-my/releases"
                target="_blank"
                rel="noopener noreferrer"
                className={cn(
                  "inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl px-4 text-xs font-medium transition-colors",
                  desktopAvailable
                    ? "border border-zinc-800 bg-zinc-900 text-zinc-200 hover:bg-zinc-800"
                    : "bg-white text-zinc-950 hover:bg-zinc-200",
                )}
              >
                <ExternalLink className="h-3.5 w-3.5" />
                View Releases on GitHub
              </a>
            </div>

            <div className="mt-4 space-y-1.5">
              <div className="flex items-center justify-between text-[11px] text-zinc-400">
                <span>Or build desktop app from source</span>
                <button
                  type="button"
                  onClick={() => {
                    void navigator.clipboard?.writeText(buildCmd);
                    setCopiedCloneCmd(true);
                    window.setTimeout(() => setCopiedCloneCmd(false), 1500);
                  }}
                  className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-zinc-300 hover:bg-zinc-800"
                >
                  {copiedCloneCmd ? (
                    <>
                      <Check className="h-3 w-3 text-emerald-400" />
                      Copied
                    </>
                  ) : (
                    <>
                      <Copy className="h-3 w-3" />
                      Copy
                    </>
                  )}
                </button>
              </div>
              <pre className="overflow-x-auto rounded-xl border border-zinc-800 bg-black/70 p-2.5 font-mono text-[11px] text-zinc-300">
                {buildCmd}
              </pre>
            </div>
          </div>
        </div>
      </div>
    );
  }

  const pendingApprovals = approvals.filter((a) => a.decision === "pending");

  const modelGroups: DropdownGroup[] = [];
  if (
    activeSession &&
    !registry?.models.some(
      (m) => m.id === activeSession.model_id && m.provider === activeSession.provider,
    )
  ) {
    modelGroups.push({
      label: `Custom (${activeSession.provider})`,
      options: [
        {
          value: `${activeSession.provider}::${activeSession.model_id}`,
          label: activeSession.model_id,
          hint: activeSession.provider,
        },
      ],
    });
  }
  for (const [prov, list] of Object.entries(fetchedModels)) {
    if (list.length > 0) {
      modelGroups.push({
        label: `Fetched (${prov})`,
        options: list.slice(0, 40).map((id) => ({
          value: `${prov}::${id}`,
          label: id,
          hint: prov,
        })),
      });
    }
  }
  if (tierFilter === "all" || tierFilter === "free") {
    modelGroups.push({
      label: "Free Models",
      options:
        freeModels.length > 0
          ? freeModels.map((m) => ({
              value: `${m.provider}::${m.id}`,
              label: m.display_name,
              hint: `${m.provider} · ${Math.round(m.context_window / 1000)}k ctx${m.supports_reasoning ? " · reasoning" : ""}`,
            }))
          : [{ value: "__none__", label: "No free models loaded", disabled: true }],
    });
  }
  if (tierFilter === "all" || tierFilter === "paid") {
    if (paidModels.length > 0) {
      modelGroups.push({
        label: "Paid Models",
        options: paidModels.map((m) => ({
          value: `${m.provider}::${m.id}`,
          label: m.display_name,
          hint: `${m.provider} · ${Math.round(m.context_window / 1000)}k ctx${m.supports_reasoning ? " · reasoning" : ""}`,
        })),
      });
    }
  }
  modelGroups.push({
    label: "Custom",
    options: [
      {
        value: "__custom_model__",
        label: "Add / pick any provider or model...",
        hint: "OpenCode, Anthropic, OpenAI, Freebuff, etc.",
      },
    ],
  });

  const tierIndex = tierFilter === "all" ? 0 : tierFilter === "free" ? 1 : 2;
  const stageSlotPadding = [
    showSessionsPanel ? "lg:pl-60" : "",
    activeSession && showChatOverlay && showWorkspacePanel
      ? "xl:pr-[740px] md:pr-[420px]"
      : activeSession && showChatOverlay
        ? "md:pr-[410px] xl:pr-[470px]"
        : activeSession && showWorkspacePanel
          ? "md:pr-80"
          : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className="flex h-dvh w-full flex-col overflow-hidden bg-black text-zinc-100">
      {/* Unified Top Toolbar */}
      <header className="relative z-40 flex flex-wrap items-center justify-between gap-1.5 border-b border-zinc-800/80 bg-zinc-950/90 px-2.5 py-2 backdrop-blur-xl sm:gap-2 sm:px-3">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5 sm:gap-2">
          <Button
            variant="ghost"
            size="icon"
            className="h-8 w-8 sm:h-7 sm:w-7"
            onClick={() =>
              setShowSessionsPanel((v) => {
                const next = !v;
                if (next && window.innerWidth < 768) {
                  setShowWorkspacePanel(false);
                }
                return next;
              })
            }
            title={showSessionsPanel ? "Hide sessions" : "Show sessions"}
          >
            {showSessionsPanel ? (
              <PanelLeftClose className="h-3.5 w-3.5" />
            ) : (
              <PanelLeftOpen className="h-3.5 w-3.5" />
            )}
          </Button>
          <div className="flex items-center gap-1.5 pr-1 text-xs font-semibold">
            <Bot className="h-4 w-4 text-zinc-200" />
            <span className="hidden sm:inline">Agent Harness</span>
          </div>
          <Button size="sm" className="h-7" onClick={handleNewSession}>
            <Plus className="h-3.5 w-3.5" />
            New
          </Button>
          {fsInfo?.allow_host_picker && (
            <Button
              size="sm"
              variant="outline"
              className="h-7"
              onClick={() => setDirPickerOpen(true)}
              title="Open a session in any local folder"
            >
              <FolderOpen className="h-3.5 w-3.5" />
              <span className="hidden lg:inline">Open Folder</span>
            </Button>
          )}

          {activeSession && (
            <>
              <div className="mx-0.5 hidden h-4 w-px bg-zinc-800 sm:block" />

              {/* Animated sliding pill for All / Free / Paid */}
              <div
                role="group"
                aria-label="Model tier"
                className="relative grid h-7 grid-cols-3 rounded-lg border border-zinc-800 bg-zinc-900 p-0.5 text-[11px]"
              >
                <div
                  className="pointer-events-none absolute inset-y-0.5 left-0.5 w-[calc((100%-4px)/3)] rounded-md bg-zinc-100 transition-transform duration-200 ease-[var(--ease-out)]"
                  style={{ transform: `translateX(${tierIndex * 100}%)` }}
                />
                {(["all", "free", "paid"] as const).map((tier) => (
                  <button
                    key={tier}
                    type="button"
                    onClick={() => handleTierSwitch(tier)}
                    className={cn(
                      "relative z-10 rounded-md px-2 capitalize transition-colors duration-150",
                      tierFilter === tier
                        ? "font-medium text-zinc-950"
                        : "text-zinc-400 hover:text-zinc-100",
                    )}
                  >
                    {tier}
                  </button>
                ))}
              </div>

              <DropdownSelect
                ariaLabel="Model"
                value={`${activeSession.provider}::${activeSession.model_id}`}
                onChange={(val) => {
                  if (val === "__custom_model__") {
                    setKeysModalOpen(true);
                    return;
                  }
                  const [provider, ...rest] = val.split("::");
                  const model_id = rest.join("::");
                  updateSettings({ provider, model_id, reasoning_effort: "" });
                }}
                groups={modelGroups}
                className="w-36 sm:w-48 xl:w-52"
                menuClassName="w-72"
              />

              <DropdownSelect
                ariaLabel="Mode"
                prefix="Mode:"
                value={activeSession.mode}
                onChange={(val) =>
                  updateSettings({ mode: val as Session["mode"] })
                }
                options={(registry?.modes ?? []).map((m) => ({
                  value: m.name,
                  label: m.name.charAt(0).toUpperCase() + m.name.slice(1),
                  hint: m.description,
                }))}
                className="w-28 sm:w-32"
                menuClassName="w-64"
              />

              {activeModelSpec?.supports_reasoning && (
                <DropdownSelect
                  ariaLabel="Reasoning effort"
                  prefix="Effort:"
                  value={activeSession.reasoning_effort || "medium"}
                  onChange={(val) => updateSettings({ reasoning_effort: val })}
                  options={(
                    activeModelSpec.reasoning_efforts ?? [
                      "low",
                      "medium",
                      "high",
                    ]
                  ).map((eff) => ({
                    value: eff,
                    label: eff,
                  }))}
                  className="w-28 sm:w-32"
                  menuClassName="w-36"
                />
              )}

              <DropdownSelect
                ariaLabel="Ponytail token saver"
                prefix="Ponytail:"
                value={activeSession.ponytail_level || "full"}
                onChange={(val) =>
                  updateSettings({
                    ponytail_level: val as Session["ponytail_level"],
                  })
                }
                options={[
                  { value: "full", label: "Full", hint: "Minimal code + check" },
                  { value: "lite", label: "Lite", hint: "Small change + note" },
                  { value: "ultra", label: "Ultra", hint: "Strictest brevity" },
                  { value: "off", label: "Off", hint: "Standard verbosity" },
                ]}
                className="hidden sm:block sm:w-32"
                menuClassName="w-52"
              />

              {activeSession.mode === "action" && (
                <label className="flex h-7 cursor-pointer items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-2 text-[11px] text-zinc-300 transition-colors hover:border-zinc-700">
                  <input
                    type="checkbox"
                    checked={activeSession.auto_approve}
                    onChange={(e) =>
                      updateSettings({ auto_approve: e.target.checked })
                    }
                    className="accent-zinc-200"
                  />
                  <ShieldCheck className="h-3.5 w-3.5 text-zinc-400" />
                  Auto
                </label>
              )}
            </>
          )}
        </div>

        <div className="flex items-center gap-1.5 text-[11px] text-zinc-400">
          {activeSession && (
            <>
              <Button
                type="button"
                variant={voice.active ? "default" : "outline"}
                size="sm"
                className="h-7"
                onClick={voice.toggle}
                title={
                  voice.active
                    ? "Disable Voice Mode"
                    : "Enable Voice Mode (listening animation + mic input)"
                }
              >
                {voice.active ? (
                  <>
                    <Mic className="h-3.5 w-3.5 animate-pulse" />
                    Voice: On
                  </>
                ) : (
                  <>
                    <MicOff className="h-3.5 w-3.5" />
                    Voice
                  </>
                )}
              </Button>
              <Button
                type="button"
                variant={voice.speakReplies ? "secondary" : "ghost"}
                size="icon"
                className="h-8 w-8 sm:h-7 sm:w-7"
                onClick={() => {
                  if (voice.isSpeaking) voice.stopSpeaking();
                  voice.setSpeakReplies((v) => !v);
                }}
                title={
                  voice.speakReplies
                    ? "Text-to-Speech: On (click to mute)"
                    : "Text-to-Speech: Off (click to unmute)"
                }
              >
                {voice.speakReplies ? (
                  <Volume2 className={cn("h-3.5 w-3.5", voice.isSpeaking && "animate-pulse text-emerald-400")} />
                ) : (
                  <VolumeX className="h-3.5 w-3.5" />
                )}
              </Button>
              <Badge variant="outline" className="hidden h-7 sm:inline-flex">
                {formatTokens(usage.total_tokens)} tok
                {usage.saved_tokens
                  ? ` · ${formatTokens(usage.saved_tokens)} saved`
                  : ""}
                {usage.context_pct ? ` · ${usage.context_pct}%` : ""}
              </Badge>
              <Button
                variant={showChatOverlay ? "secondary" : "ghost"}
                size="sm"
                className="h-8 gap-1.5 px-2 sm:h-7"
                onClick={() => setShowChatOverlay((v) => !v)}
                title={showChatOverlay ? "Close chat panel" : "Open chat panel"}
              >
                <MessageSquare className="h-3.5 w-3.5" />
                <span className="hidden md:inline">Chat</span>
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="h-8 w-8 sm:h-7 sm:w-7"
                onClick={() =>
                  setShowWorkspacePanel((v) => {
                    const next = !v;
                    if (next && window.innerWidth < 768) {
                      setShowSessionsPanel(false);
                    }
                    return next;
                  })
                }
                title={
                  showWorkspacePanel
                    ? "Hide files & diff drawer"
                    : "Show files & diff drawer"
                }
              >
                {showWorkspacePanel ? (
                  <PanelRightClose className="h-3.5 w-3.5" />
                ) : (
                  <PanelRightOpen className="h-3.5 w-3.5" />
                )}
              </Button>
              {isRunning && (
                <Button
                  variant="destructive"
                  size="sm"
                  className="h-7"
                  onClick={() => api.stopRun(activeSession.id)}
                >
                  <Square className="h-3 w-3 fill-current" />
                  Stop
                </Button>
              )}
            </>
          )}
          <Button
            variant="outline"
            size="sm"
            className="h-7"
            onClick={() => setKeysModalOpen(true)}
          >
            <KeyRound className="h-3.5 w-3.5" />
            <span className="hidden md:inline">Keys ({keys.length})</span>
          </Button>
          {!localMode && (
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              onClick={() => api.logout().then(() => setUser(null))}
              title="Sign out"
            >
              <LogOut className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      </header>

      {/* Main Stage + Smooth Drawers */}
      <main className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-black">
        <ParticleAgent
          state={activeSession ? derivedParticleState : "idle"}
          className="absolute inset-0"
          slotContainerClassName={stageSlotPadding}
        />

        {/* Mobile tap-to-dismiss backdrop when a side drawer is open */}
        {(showSessionsPanel || (activeSession && showWorkspacePanel)) && (
          <div
            aria-hidden
            onClick={() => {
              setShowSessionsPanel(false);
              setShowWorkspacePanel(false);
            }}
            className="fixed inset-0 z-20 bg-black/55 backdrop-blur-[1px] md:hidden"
          />
        )}

        {/* Animated Left Sessions Sidebar Drawer */}
        <aside
          aria-hidden={!showSessionsPanel}
          className={cn(
            "drawer-panel absolute inset-y-0 left-0 z-30 flex w-[min(82vw,260px)] flex-col border-r border-zinc-800/90 bg-zinc-950/92 shadow-2xl backdrop-blur-xl sm:w-60",
            showSessionsPanel
              ? "translate-x-0 opacity-100"
              : "pointer-events-none -translate-x-full opacity-0",
          )}
        >
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-3 py-2 text-[11px] font-medium text-zinc-400">
            <span>Sessions</span>
            <button
              type="button"
              onClick={() => setShowSessionsPanel(false)}
              className="rounded p-0.5 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200 lg:hidden"
              aria-label="Close sessions drawer"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>

          <div className="min-h-0 flex-1 space-y-1 overflow-y-auto overscroll-contain p-2">
            {sessions.length === 0 ? (
              <div className="px-2 py-4 text-xs text-zinc-500">
                Create a session to start coding.
              </div>
            ) : (
              sessions.map((s) => (
                <div
                  key={s.id}
                  className={cn(
                    "interactive-item group flex items-center justify-between rounded-lg px-2.5 py-2 text-xs",
                    activeId === s.id
                      ? "bg-zinc-800/90 text-white"
                      : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200",
                  )}
                >
                  <button
                    type="button"
                    onClick={() => {
                      setActiveId(s.id);
                      if (window.innerWidth < 1024) {
                        setShowSessionsPanel(false);
                      }
                    }}
                    className="min-w-0 flex-1 text-left"
                  >
                    <div className="truncate font-medium">{s.title}</div>
                    <div className="truncate text-[10px] text-zinc-500">
                      {s.mode} · {s.model_id}
                    </div>
                  </button>
                  <button
                    type="button"
                    onClick={() => handleDeleteSession(s.id)}
                    className="ml-2 hidden text-zinc-500 transition-colors hover:text-red-400 group-hover:block"
                    title="Delete session"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))
            )}
          </div>

          <div className="space-y-1 border-t border-zinc-800/80 px-3 py-2.5 text-[11px] text-zinc-500">
            <div className="truncate text-zinc-300">{user.email}</div>
            {fsInfo?.user_workspaces_root && (
              <div
                className="truncate font-mono text-[10px] text-zinc-500"
                title={fsInfo.user_workspaces_root}
              >
                {fsInfo.user_workspaces_root}
              </div>
            )}
          </div>
        </aside>

        {activeSession ? (
          <>
            {errorBanner && (
              <div
                className={cn(
                  "relative z-20 flex items-center justify-between border-b border-red-900/60 bg-red-950/75 px-4 py-2 text-xs text-red-200 backdrop-blur-md transition-[margin] duration-200",
                )}
              >
                <span>{errorBanner}</span>
                <button
                  type="button"
                  onClick={() => setErrorBanner(null)}
                  className="text-red-300 hover:text-white"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </div>
            )}

            {/* Open Agent Stage: Voice-First Dock (default) + Manual Session Chat Rail */}
            <div className="pointer-events-none relative z-10 flex min-h-0 flex-1 items-end justify-between gap-2 p-2 sm:gap-3 sm:p-3">
              {/* Unobstructed agent stage status pill (glides right of left drawer) */}
              <div
                className={cn(
                  "drawer-panel hidden items-center gap-2 rounded-full border border-zinc-800/80 bg-zinc-950/75 px-3 py-1.5 text-[11px] text-zinc-300 backdrop-blur-md lg:inline-flex",
                  showSessionsPanel ? "translate-x-60" : "translate-x-0",
                )}
              >
                <span
                  className={`h-2 w-2 rounded-full ${
                    derivedParticleState === "error"
                      ? "bg-red-400"
                      : derivedParticleState === "idle"
                        ? "bg-zinc-400"
                        : "animate-pulse bg-emerald-400"
                  }`}
                />
                <span className="capitalize">{derivedParticleState}</span>
                {voice.isSpeaking ? (
                  <button
                    type="button"
                    onClick={voice.stopSpeaking}
                    className="pointer-events-auto ml-1 rounded-full bg-zinc-800 px-2 py-0.5 text-[10px] text-zinc-200 hover:bg-zinc-700"
                  >
                    Mute reply
                  </button>
                ) : voice.active ? (
                  <span className="text-zinc-500">· Mic live</span>
                ) : null}
              </div>

              {!showChatOverlay ? (
                <div
                  className={cn(
                    "pointer-events-none flex flex-1 justify-center pb-[max(0.5rem,env(safe-area-inset-bottom))] transition-[padding] duration-250 ease-[var(--ease-drawer)]",
                    stageSlotPadding,
                  )}
                >
                <div className="pointer-events-none flex w-full max-w-xl flex-col items-center gap-2.5">
                  {pendingApprovals.map((ap) => (
                    <div
                      key={ap.id}
                      className="pointer-events-auto w-full rounded-2xl border border-amber-700/70 bg-amber-950/85 p-3 text-xs shadow-xl backdrop-blur-xl"
                    >
                      <div className="mb-1.5 font-semibold text-amber-200">
                        {ap.approval_type === "plan"
                          ? "Approve Plan?"
                          : `Approve ${ap.payload.tool_name} (${ap.payload.permission})?`}
                      </div>
                      {ap.payload.arguments ? (
                        <pre className="mb-2 max-h-24 overflow-auto rounded-lg bg-black/70 p-2 font-mono text-[11px] text-zinc-300">
                          {JSON.stringify(ap.payload.arguments, null, 2)}
                        </pre>
                      ) : null}
                      <div className="flex gap-2">
                        <Button
                          size="sm"
                          onClick={() =>
                            api.decideApproval(activeSession.id, ap.id, "approved")
                          }
                        >
                          <Check className="h-3.5 w-3.5" />
                          Approve
                        </Button>
                        <Button
                          variant="destructive"
                          size="sm"
                          onClick={() =>
                            api.decideApproval(activeSession.id, ap.id, "rejected")
                          }
                        >
                          <X className="h-3.5 w-3.5" />
                          Reject
                        </Button>
                      </div>
                    </div>
                  ))}

                  {(streamText || voice.isSpeaking || voice.lastSpokenText) && (
                    <div className="pointer-events-auto w-full rounded-2xl border border-zinc-800/90 bg-zinc-950/82 px-4 py-2.5 shadow-xl backdrop-blur-xl">
                      <div className="mb-1 flex items-center justify-between gap-2 text-[10px] font-medium uppercase tracking-wider text-zinc-400">
                        <span className="inline-flex items-center gap-1.5">
                          <span
                            className={cn(
                              "h-1.5 w-1.5 rounded-full",
                              voice.isSpeaking
                                ? "animate-pulse bg-emerald-400"
                                : isRunning
                                  ? "animate-pulse bg-amber-400"
                                  : "bg-zinc-500",
                            )}
                          />
                          {voice.isSpeaking
                            ? "Speaking"
                            : isRunning
                              ? "Thinking"
                              : "Last response"}
                        </span>
                        {voice.isSpeaking && (
                          <button
                            type="button"
                            onClick={voice.stopSpeaking}
                            className="rounded px-1.5 py-0.5 text-[10px] text-zinc-300 hover:bg-zinc-800 hover:text-white"
                          >
                            Stop audio
                          </button>
                        )}
                      </div>
                      <p className="line-clamp-3 text-xs leading-relaxed text-zinc-200">
                        {streamText || voice.lastSpokenText}
                      </p>
                    </div>
                  )}

                  <form
                    onSubmit={handleSend}
                    className="pointer-events-auto flex w-full items-center gap-2 rounded-full border border-zinc-800/90 bg-zinc-950/88 p-1.5 shadow-2xl backdrop-blur-xl"
                  >
                    <Button
                      type="button"
                      variant={voice.active ? "default" : "outline"}
                      size="icon"
                      onClick={voice.toggle}
                      className={cn(
                        "h-9 w-9 shrink-0 rounded-full",
                        voice.active && "bg-white text-zinc-950 hover:bg-zinc-200",
                      )}
                      title={
                        voice.active
                          ? "Stop voice listening"
                          : "Start voice chat"
                      }
                    >
                      {voice.active ? (
                        <Mic className="h-4 w-4 animate-pulse" />
                      ) : (
                        <MicOff className="h-4 w-4" />
                      )}
                    </Button>
                    <Input
                      value={promptInput}
                      onChange={(e) => setPromptInput(e.target.value)}
                      placeholder={
                        voice.isSpeaking
                          ? "Speaking reply..."
                          : voice.active
                            ? "Listening — speak now..."
                            : "Speak or type a coding task..."
                      }
                      disabled={isRunning}
                      className="h-9 border-0 bg-transparent px-1 text-xs shadow-none focus-visible:ring-0"
                    />
                    {promptInput.trim() && (
                      <Button
                        type="submit"
                        size="icon"
                        disabled={isRunning}
                        className="h-8 w-8 shrink-0 rounded-full"
                        title="Send"
                      >
                        <Send className="h-3.5 w-3.5" />
                      </Button>
                    )}
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      className="h-8 shrink-0 gap-1.5 rounded-full px-2.5 text-xs text-zinc-300 hover:bg-zinc-800"
                      onClick={() => setShowChatOverlay(true)}
                      title="Open full chat history"
                    >
                      <MessageSquare className="h-3.5 w-3.5" />
                      <span>Chat</span>
                    </Button>
                  </form>
                </div>
                </div>
              ) : (
              <div
                className={cn(
                  "drawer-panel relative h-full min-w-0 w-full md:w-[380px] xl:w-[440px]",
                  showWorkspacePanel
                    ? "md:-translate-x-80"
                    : "translate-x-0",
                )}
              >
                <section
                  aria-hidden={!showChatOverlay}
                  className={cn(
                    "pointer-events-auto flex h-full w-full flex-col overflow-hidden rounded-2xl border border-zinc-800/90 bg-zinc-950/84 shadow-2xl backdrop-blur-xl transition-[opacity,transform] duration-200 ease-[var(--ease-out)]",
                    showChatOverlay
                      ? "scale-100 opacity-100"
                      : "pointer-events-none scale-[0.96] opacity-0",
                  )}
                >
                  <div className="flex items-center justify-between border-b border-zinc-800/80 px-3.5 py-2 text-[11px]">
                    <span className="font-medium text-zinc-300">
                      Session Chat
                    </span>
                    <div className="flex items-center gap-2 text-zinc-500">
                      <span>{timeline.entries.length} msgs</span>
                      <button
                        type="button"
                        onClick={() => setShowChatOverlay(false)}
                        className="rounded p-0.5 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
                        title="Minimize chat rail"
                      >
                        <EyeOff className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>

                  <div
                    ref={scrollContainerRef}
                    onScroll={() => {
                      const el = scrollContainerRef.current;
                      if (!el) return;
                      const nearBottom =
                        el.scrollHeight - el.scrollTop - el.clientHeight < 120;
                      stickToBottomRef.current = nearBottom;
                      setShowJumpToBottom(
                        !nearBottom && timeline.entries.length > 0,
                      );
                    }}
                    className="min-h-0 flex-1 space-y-3 overflow-y-auto overscroll-contain px-3 py-3 sm:px-3.5"
                  >
                    {timeline.entries.length === 0 &&
                      !streamText &&
                      !isRunning && (
                        <div className="flex h-full flex-col justify-end gap-2 pb-2">
                          <div className="text-[11px] text-zinc-500">
                            Quick start
                          </div>
                          <div className="flex flex-col gap-1.5">
                            {STARTER_PROMPTS.map((sample) => (
                              <button
                                key={sample}
                                type="button"
                                onClick={() => void sendPromptText(sample)}
                                className="inline-flex items-center gap-2 rounded-xl border border-zinc-800/90 bg-zinc-900/70 px-3 py-2 text-left text-[11px] text-zinc-300 transition-colors hover:border-zinc-600 hover:text-white"
                              >
                                <Sparkles className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
                                <span>{sample}</span>
                              </button>
                            ))}
                          </div>
                        </div>
                      )}

                    {timeline.entries.map(({ msg, tools }) => {
                      if (msg.role === "user") {
                        return (
                          <div
                            key={msg.id}
                            className="ml-auto max-w-[88%] break-words rounded-2xl border border-zinc-700/80 bg-zinc-800/90 px-3.5 py-2 text-[12.5px] leading-relaxed text-zinc-100 shadow-md"
                          >
                            <div className="whitespace-pre-wrap">
                              {msg.content}
                            </div>
                          </div>
                        );
                      }

                      const hasText = msg.content.trim() !== "";
                      const hasReasoning =
                        (msg.reasoning_content?.trim() ?? "") !== "";

                      return (
                        <div key={msg.id} className="flex min-w-0 flex-col gap-1.5">
                          {hasText ? (
                            <div className="min-w-0 break-words rounded-2xl border border-zinc-800/90 bg-zinc-900/75 px-3.5 py-2.5 shadow-md">
                              {hasReasoning && (
                                <details className="mb-2 rounded-xl border border-zinc-800/80 bg-black/50 px-2.5 py-1">
                                  <summary className="flex cursor-pointer items-center gap-1.5 text-[11px] text-zinc-400 hover:text-zinc-200">
                                    <Brain className="h-3 w-3" />
                                    Thinking
                                  </summary>
                                  <pre className="mt-1.5 max-h-44 overflow-auto whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-400">
                                    {msg.reasoning_content}
                                  </pre>
                                </details>
                              )}
                              <Suspense fallback={<div className="text-xs text-zinc-400">{msg.content}</div>}>
                                <MarkdownMessage content={msg.content} />
                              </Suspense>
                            </div>
                          ) : hasReasoning ? (
                            <details className="rounded-xl border border-zinc-800/80 bg-zinc-900/60 px-2.5 py-1.5">
                              <summary className="flex cursor-pointer items-center gap-1.5 text-[11px] text-zinc-400 hover:text-zinc-200">
                                <Brain className="h-3 w-3" />
                                Thinking step
                              </summary>
                              <pre className="mt-1.5 max-h-44 overflow-auto whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-400">
                                {msg.reasoning_content}
                              </pre>
                            </details>
                          ) : null}

                          {tools.length > 0 && (
                            <div className="space-y-1.5">
                              {tools.map((tc) => (
                                <ToolCallCard
                                  key={tc.call_id + tc.id}
                                  item={tc}
                                />
                              ))}
                            </div>
                          )}
                        </div>
                      );
                    })}

                    {timeline.liveTools.length > 0 && (
                      <div className="space-y-1.5">
                        {timeline.liveTools.map((tc) => (
                          <ToolCallCard key={tc.call_id + tc.id} item={tc} />
                        ))}
                      </div>
                    )}

                    {(streamReasoning || streamText) && (
                      <div className="rounded-2xl border border-zinc-700/90 bg-zinc-900/85 px-3.5 py-2.5 shadow-md">
                        <div className="mb-1.5 flex items-center gap-2 text-[10px] font-semibold uppercase tracking-wider text-emerald-400">
                          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-400" />
                          streaming
                        </div>
                        {streamReasoning && (
                          <pre className="mb-2 max-h-40 overflow-auto whitespace-pre-wrap rounded-xl bg-black/60 p-2 font-mono text-[11px] text-zinc-400">
                            {streamReasoning}
                          </pre>
                        )}
                        {streamText && (
                          <Suspense fallback={<div className="text-xs text-zinc-300">{streamText}</div>}>
                            <MarkdownMessage content={streamText} />
                          </Suspense>
                        )}
                      </div>
                    )}

                    {pendingApprovals.map((ap) => (
                      <div
                        key={ap.id}
                        className="rounded-2xl border border-amber-700/70 bg-amber-950/75 p-3 text-xs shadow-md"
                      >
                        <div className="mb-1 font-semibold text-amber-200">
                          {ap.approval_type === "plan"
                            ? "Approve Plan?"
                            : `Approve ${ap.payload.tool_name} (${ap.payload.permission})?`}
                        </div>
                        {ap.payload.arguments ? (
                          <pre className="mb-2 max-h-28 overflow-auto rounded-lg bg-black/70 p-2 font-mono text-[11px] text-zinc-300">
                            {JSON.stringify(ap.payload.arguments, null, 2)}
                          </pre>
                        ) : null}
                        <div className="flex gap-2">
                          <Button
                            size="sm"
                            onClick={() =>
                              api.decideApproval(
                                activeSession.id,
                                ap.id,
                                "approved",
                              )
                            }
                          >
                            <Check className="h-3.5 w-3.5" />
                            Approve
                          </Button>
                          <Button
                            variant="destructive"
                            size="sm"
                            onClick={() =>
                              api.decideApproval(
                                activeSession.id,
                                ap.id,
                                "rejected",
                              )
                            }
                          >
                            <X className="h-3.5 w-3.5" />
                            Reject
                          </Button>
                        </div>
                      </div>
                    ))}
                    <div ref={chatEndRef} />
                  </div>

                  {showJumpToBottom && (
                    <div className="pointer-events-none absolute bottom-16 left-0 right-0 flex justify-center">
                      <Button
                        type="button"
                        size="sm"
                        variant="secondary"
                        className="pointer-events-auto h-7 rounded-full border border-zinc-700 bg-zinc-900/95 px-3 text-[11px] shadow-lg"
                        onClick={() => {
                          stickToBottomRef.current = true;
                          setShowJumpToBottom(false);
                          scrollToBottom("smooth");
                        }}
                      >
                        <ArrowDown className="h-3 w-3" />
                        Latest
                      </Button>
                    </div>
                  )}

                  <form
                    onSubmit={handleSend}
                    className="flex gap-2 border-t border-zinc-800/80 bg-zinc-950/90 p-2.5"
                  >
                    <Button
                      type="button"
                      variant={voice.active ? "default" : "outline"}
                      size="icon"
                      onClick={voice.toggle}
                      title={
                        voice.active ? "Stop Voice Mode" : "Start Voice Mode"
                      }
                    >
                      {voice.active ? (
                        <Mic className="h-4 w-4 animate-pulse" />
                      ) : (
                        <MicOff className="h-4 w-4" />
                      )}
                    </Button>
                    <Input
                      value={promptInput}
                      onChange={(e) => setPromptInput(e.target.value)}
                      placeholder={
                        voice.active
                          ? "Listening — speak or type..."
                          : keys.length === 0
                            ? "Add API key in Settings first..."
                            : "Ask or give a coding task..."
                      }
                      disabled={isRunning}
                    />
                    <Button
                      type="submit"
                      size="icon"
                      disabled={isRunning || !promptInput.trim()}
                      title="Send"
                    >
                      <Send className="h-3.5 w-3.5" />
                    </Button>
                  </form>
                </section>
              </div>
              )}
            </div>
          </>
        ) : (
          <div className="pointer-events-none relative z-10 flex flex-1 flex-col items-center justify-end gap-3 p-10 text-center">
            <div className="pointer-events-auto max-w-sm space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-950/80 p-5 backdrop-blur-md">
              <h2 className="text-sm font-semibold">No active session</h2>
              <p className="text-xs text-zinc-400">
                Create a coding session to launch an isolated workspace and run tasks with Ask, Plan, or Action mode.
              </p>
              <div className="flex flex-wrap justify-center gap-2 pt-1">
                <Button onClick={handleNewSession}>
                  <Plus className="h-3.5 w-3.5" />
                  New Session
                </Button>
                {fsInfo?.allow_host_picker && (
                  <Button
                    variant="outline"
                    onClick={() => setDirPickerOpen(true)}
                  >
                    <FolderOpen className="h-3.5 w-3.5" />
                    Open Folder
                  </Button>
                )}
              </div>
            </div>
          </div>
        )}

        <Suspense fallback={null}>
          <WorkspacePanel
            open={Boolean(activeSession && showWorkspacePanel)}
            sessionId={activeSession?.id ?? null}
            workspacePath={activeSession?.workspace_path}
            files={files}
            selectedPath={selectedPath}
            fileContent={fileContent}
            diffText={diffText}
            onSelectFile={handleSelectFile}
            onRefresh={() => activeSession && loadWorkspace(activeSession.id)}
            onClose={() => setShowWorkspacePanel(false)}
          />
        </Suspense>
      </main>

      <Suspense fallback={null}>
        <ApiKeyModal
          open={keysModalOpen}
          keys={keys}
          presets={registry?.providers ?? []}
          hasActiveSession={Boolean(activeSession)}
          onClose={() => setKeysModalOpen(false)}
          onUpdated={() => refreshMeta().catch(() => {})}
          onUseModel={(provider, modelId) => {
            void updateSettings({
              provider,
              model_id: modelId,
              reasoning_effort: "",
            });
          }}
          onModelsFetched={(provider, models) => {
            setFetchedModels((prev) => ({ ...prev, [provider]: models }));
          }}
        />

        <DirectoryPickerModal
          open={dirPickerOpen}
          fsInfo={fsInfo}
          onClose={() => setDirPickerOpen(false)}
          onSelectDirectory={(dirPath) => createSessionInDir(dirPath)}
        />
      </Suspense>
    </div>
  );
}
