import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Bot,
  Check,
  Eye,
  EyeOff,
  KeyRound,
  LogOut,
  Mic,
  MicOff,
  PanelRightClose,
  PanelRightOpen,
  Plus,
  Send,
  ShieldCheck,
  Square,
  Trash2,
  Volume2,
  VolumeX,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  ParticleAgent,
  type ParticleAgentState,
} from "@/components/ui/particle-agent";
import { ToolCallCard } from "@/components/chat/ToolCallCard";
import { WorkspacePanel } from "@/components/workspace/WorkspacePanel";
import { ApiKeyModal } from "@/components/session/ApiKeyModal";
import { useVoiceMode } from "@/hooks/useVoiceMode";
import { api } from "@/lib/api";
import type {
  APIKeyMeta,
  ApprovalItem,
  Registry,
  Session,
  StoredMessage,
  ToolCallItem,
  UsageTotals,
  User,
  WorkspaceFileNode,
} from "@/lib/types";

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [authChecked, setAuthChecked] = useState(false);
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [authError, setAuthError] = useState<string | null>(null);

  const [registry, setRegistry] = useState<Registry | null>(null);
  const [keys, setKeys] = useState<APIKeyMeta[]>([]);
  const [keysModalOpen, setKeysModalOpen] = useState(false);
  const [tierFilter, setTierFilter] = useState<"all" | "free" | "paid">("all");
  const [showWorkspacePanel, setShowWorkspacePanel] = useState(true);
  const [showChatOverlay, setShowChatOverlay] = useState(true);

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

  const chatEndRef = useRef<HTMLDivElement>(null);

  const refreshMeta = useCallback(async () => {
    const [reg, sessRes, keysRes] = await Promise.all([
      api.getRegistry(),
      api.listSessions(),
      api.listKeys(),
    ]);
    setRegistry(reg);
    setSessions(sessRes.sessions);
    setKeys(keysRes.keys);
    return sessRes.sessions;
  }, []);

  useEffect(() => {
    api
      .me()
      .then(async (res) => {
        setUser(res.user);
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
      loadSessionDetail(activeId).catch(() => {});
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
            voice.speak(lastAssistant.content);
          }
        })
        .catch(() => {});
      refreshMeta().catch(() => {});
    });

    return () => es.close();
  }, [user, activeId, loadSessionDetail, loadWorkspace, refreshMeta]);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, streamText, toolCalls, approvals]);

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

  const handleAuth = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthError(null);
    try {
      const res =
        authMode === "register"
          ? await api.register(email, password)
          : await api.login(email, password);
      setUser(res.user);
      const list = await refreshMeta();
      setActiveId(list[0]?.id || null);
    } catch (err) {
      setAuthError(
        err instanceof Error ? err.message : "Authentication failed",
      );
    }
  };

  const handleNewSession = async () => {
    const preferredPool =
      tierFilter === "paid"
        ? paidModels
        : tierFilter === "free"
          ? freeModels
          : freeModels.length > 0
            ? freeModels
            : (registry?.models ?? []);
    const defaultModel = preferredPool[0] ?? registry?.models[0];
    const res = await api.createSession({
      title: `Session ${sessions.length + 1}`,
      provider: defaultModel?.provider ?? "openrouter",
      model_id: defaultModel?.id ?? "openrouter/free",
      mode: "action",
      auto_approve: false,
    });
    await refreshMeta();
    setActiveId(res.session.id);
  };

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
      setShowChatOverlay(true);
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

  const derivedParticleState: ParticleAgentState = voice.active
    ? "listening"
    : !isRunning && promptInput.trim().length > 0
      ? "listening"
      : agentVisualState;

  if (!authChecked) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-zinc-950 text-xs text-zinc-400">
        Loading harness...
      </div>
    );
  }

  if (!user) {
    return (
      <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-black p-4">
        <ParticleAgent state="idle" className="absolute inset-0 opacity-75" />
        <div className="relative z-10 w-full max-w-sm rounded-2xl border border-zinc-800/90 bg-zinc-950/85 p-6 backdrop-blur-xl">
          <div className="mb-4 flex items-center gap-2">
            <Bot className="h-5 w-5 text-zinc-100" />
            <h1 className="text-base font-semibold">Custom Agent Harness</h1>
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
    );
  }

  const pendingApprovals = approvals.filter((a) => a.decision === "pending");
  const visibleMessages = messages.filter(
    (m) =>
      m.role === "user" ||
      (m.role === "assistant" && (m.content || m.reasoning_content)),
  );

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-black text-zinc-100">
      {/* Left Sidebar: Sessions */}
      <aside className="flex w-64 shrink-0 flex-col border-r border-zinc-800 bg-zinc-950/95">
        <div className="flex items-center justify-between border-b border-zinc-800 p-3">
          <div className="flex items-center gap-2 text-xs font-semibold">
            <Bot className="h-4 w-4 text-zinc-200" />
            <span>Agent Harness</span>
          </div>
          <Button size="sm" onClick={handleNewSession}>
            <Plus className="h-3.5 w-3.5" />
            New
          </Button>
        </div>

        <div className="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
          {sessions.length === 0 ? (
            <div className="px-2 py-4 text-xs text-zinc-500">
              Create a session to start coding.
            </div>
          ) : (
            sessions.map((s) => (
              <div
                key={s.id}
                className={`group flex items-center justify-between rounded-lg px-2.5 py-2 text-xs transition-colors ${
                  activeId === s.id
                    ? "bg-zinc-800 text-white"
                    : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                }`}
              >
                <button
                  type="button"
                  onClick={() => setActiveId(s.id)}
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
                  className="ml-2 hidden text-zinc-500 hover:text-red-400 group-hover:block"
                  title="Delete session"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))
          )}
        </div>

        <div className="space-y-2 border-t border-zinc-800 p-3 text-xs">
          <div className="truncate text-[11px] text-zinc-500">{user.email}</div>
          <div className="flex gap-2">
            <Button
              variant="outline"
              size="sm"
              className="flex-1"
              onClick={() => setKeysModalOpen(true)}
            >
              <KeyRound className="h-3.5 w-3.5" />
              API Keys ({keys.length})
            </Button>
            <Button
              variant="ghost"
              size="icon"
              onClick={() => api.logout().then(() => setUser(null))}
              title="Sign out"
            >
              <LogOut className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
      </aside>

      {/* Main Screen: Full-screen ParticleAgent stage + floating controls & chat */}
      <main className="relative flex min-w-0 flex-1 flex-col overflow-hidden bg-black">
        <ParticleAgent
          state={activeSession ? derivedParticleState : "idle"}
          className="absolute inset-0"
        />

        {activeSession ? (
          <>
            <header className="relative z-10 flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800/80 bg-zinc-950/75 px-4 py-2.5 backdrop-blur-md">
              <div className="flex flex-wrap items-center gap-2">
                {/* Separate Free / Paid Model Tier Selector */}
                <div
                  role="group"
                  aria-label="Model tier"
                  className="flex h-8 items-center rounded-lg border border-zinc-800 bg-zinc-900 p-0.5 text-[11px]"
                >
                  {(["all", "free", "paid"] as const).map((tier) => (
                    <button
                      key={tier}
                      type="button"
                      onClick={() => handleTierSwitch(tier)}
                      className={`rounded-md px-2 py-1 capitalize transition-colors ${
                        tierFilter === tier
                          ? "bg-zinc-100 font-medium text-zinc-950"
                          : "text-zinc-400 hover:text-zinc-100"
                      }`}
                    >
                      {tier}
                    </button>
                  ))}
                </div>

                <select
                  aria-label="Model"
                  value={`${activeSession.provider}::${activeSession.model_id}`}
                  onChange={(e) => {
                    const [provider, model_id] = e.target.value.split("::");
                    updateSettings({ provider, model_id, reasoning_effort: "" });
                  }}
                  className="h-8 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 text-xs text-zinc-100"
                >
                  {(tierFilter === "all" || tierFilter === "free") &&
                    (freeModels.length > 0 ? (
                      <optgroup label="Free Models">
                        {freeModels.map((m) => (
                          <option
                            key={`${m.provider}::${m.id}`}
                            value={`${m.provider}::${m.id}`}
                          >
                            {m.display_name}
                          </option>
                        ))}
                      </optgroup>
                    ) : (
                      <option value="" disabled>
                        No free models loaded (restart backend)
                      </option>
                    ))}
                  {(tierFilter === "all" || tierFilter === "paid") &&
                    paidModels.length > 0 && (
                      <optgroup label="Paid Models">
                        {paidModels.map((m) => (
                          <option
                            key={`${m.provider}::${m.id}`}
                            value={`${m.provider}::${m.id}`}
                          >
                            {m.display_name}
                          </option>
                        ))}
                      </optgroup>
                    )}
                </select>

                <select
                  aria-label="Mode"
                  value={activeSession.mode}
                  onChange={(e) =>
                    updateSettings({
                      mode: e.target.value as Session["mode"],
                    })
                  }
                  className="h-8 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 text-xs capitalize text-zinc-100"
                >
                  {registry?.modes.map((m) => (
                    <option key={m.name} value={m.name}>
                      Mode: {m.name}
                    </option>
                  ))}
                </select>

                {activeModelSpec?.supports_reasoning && (
                  <select
                    aria-label="Reasoning effort"
                    value={activeSession.reasoning_effort || "medium"}
                    onChange={(e) =>
                      updateSettings({ reasoning_effort: e.target.value })
                    }
                    className="h-8 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 text-xs text-zinc-100"
                  >
                    {(
                      activeModelSpec.reasoning_efforts ?? [
                        "low",
                        "medium",
                        "high",
                      ]
                    ).map((eff) => (
                      <option key={eff} value={eff}>
                        Effort: {eff}
                      </option>
                    ))}
                  </select>
                )}

                {activeSession.mode === "action" && (
                  <label className="flex cursor-pointer items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs text-zinc-300">
                    <input
                      type="checkbox"
                      checked={activeSession.auto_approve}
                      onChange={(e) =>
                        updateSettings({ auto_approve: e.target.checked })
                      }
                      className="accent-zinc-200"
                    />
                    <ShieldCheck className="h-3.5 w-3.5 text-zinc-400" />
                    Auto-approve
                  </label>
                )}
              </div>

              <div className="flex items-center gap-2 text-[11px] text-zinc-400">
                <Button
                  type="button"
                  variant={voice.active ? "default" : "outline"}
                  size="sm"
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
                {voice.active && (
                  <Button
                    type="button"
                    variant={voice.speakReplies ? "secondary" : "ghost"}
                    size="icon"
                    onClick={() => voice.setSpeakReplies((v) => !v)}
                    title={
                      voice.speakReplies
                        ? "Disable spoken replies"
                        : "Read assistant replies aloud"
                    }
                  >
                    {voice.speakReplies ? (
                      <Volume2 className="h-3.5 w-3.5" />
                    ) : (
                      <VolumeX className="h-3.5 w-3.5" />
                    )}
                  </Button>
                )}
                <Badge variant="outline" className="capitalize">
                  {derivedParticleState}
                </Badge>
                <Badge variant="outline">
                  {usage.total_tokens.toLocaleString()} tok
                </Badge>
                {usage.context_pct ? (
                  <Badge variant="outline">{usage.context_pct}% ctx</Badge>
                ) : null}
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => setShowChatOverlay((v) => !v)}
                  title={showChatOverlay ? "Hide chat overlay" : "Show chat overlay"}
                >
                  {showChatOverlay ? (
                    <EyeOff className="h-3.5 w-3.5" />
                  ) : (
                    <Eye className="h-3.5 w-3.5" />
                  )}
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => setShowWorkspacePanel((v) => !v)}
                  title={
                    showWorkspacePanel
                      ? "Hide files & diff panel"
                      : "Show files & diff panel"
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
                    onClick={() => api.stopRun(activeSession.id)}
                  >
                    <Square className="h-3 w-3 fill-current" />
                    Stop
                  </Button>
                )}
              </div>
            </header>

            {errorBanner && (
              <div className="relative z-10 flex items-center justify-between border-b border-red-900/60 bg-red-950/70 px-4 py-2 text-xs text-red-200 backdrop-blur-md">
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

            {/* Pointer-events-none lets mouse hover reach ParticleAgent across open space */}
            <div className="pointer-events-none relative z-10 min-h-0 flex-1 overflow-y-auto p-4">
              {showChatOverlay && (
                <div className="mx-auto flex max-w-3xl flex-col gap-3">
                  {visibleMessages.map((m) => (
                    <div
                      key={m.id}
                      className={`pointer-events-auto rounded-2xl px-4 py-3 text-xs leading-relaxed backdrop-blur-md ${
                        m.role === "user"
                          ? "ml-auto max-w-2xl border border-zinc-700/80 bg-zinc-800/80 text-zinc-100"
                          : "max-w-3xl border border-zinc-800/90 bg-zinc-950/80 text-zinc-200"
                      }`}
                    >
                      <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
                        {m.role}
                      </div>
                      {m.reasoning_content && (
                        <details className="mb-2 rounded-lg border border-zinc-800 bg-zinc-950/70 p-2">
                          <summary className="cursor-pointer text-[11px] text-zinc-400">
                            Reasoning
                          </summary>
                          <pre className="mt-1 whitespace-pre-wrap font-mono text-[11px] text-zinc-400">
                            {m.reasoning_content}
                          </pre>
                        </details>
                      )}
                      <div className="whitespace-pre-wrap">{m.content}</div>
                    </div>
                  ))}

                  {toolCalls.length > 0 && (
                    <div className="pointer-events-auto max-w-3xl space-y-2">
                      {toolCalls.map((tc) => (
                        <ToolCallCard key={tc.call_id + tc.id} item={tc} />
                      ))}
                    </div>
                  )}

                  {(streamReasoning || streamText) && (
                    <div className="pointer-events-auto max-w-3xl rounded-2xl border border-zinc-700/90 bg-zinc-950/85 px-4 py-3 text-xs leading-relaxed backdrop-blur-md">
                      <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-emerald-400">
                        assistant (streaming)
                      </div>
                      {streamReasoning && (
                        <pre className="mb-2 whitespace-pre-wrap rounded-lg bg-zinc-950/80 p-2 font-mono text-[11px] text-zinc-400">
                          {streamReasoning}
                        </pre>
                      )}
                      <div className="whitespace-pre-wrap text-zinc-100">
                        {streamText}
                      </div>
                    </div>
                  )}

                  {pendingApprovals.map((ap) => (
                    <div
                      key={ap.id}
                      className="pointer-events-auto max-w-2xl rounded-2xl border border-amber-700/70 bg-amber-950/60 p-3 text-xs backdrop-blur-md"
                    >
                      <div className="mb-1 font-semibold text-amber-200">
                        {ap.approval_type === "plan"
                          ? "Approve Plan?"
                          : `Approve ${ap.payload.tool_name} (${ap.payload.permission})?`}
                      </div>
                      {ap.payload.arguments ? (
                        <pre className="mb-2 max-h-32 overflow-auto rounded-lg bg-zinc-950/90 p-2 font-mono text-[11px] text-zinc-300">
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
              )}
            </div>

            <form
              onSubmit={handleSend}
              className="relative z-10 flex gap-2 border-t border-zinc-800/80 bg-zinc-950/80 p-3 backdrop-blur-md"
            >
              <Button
                type="button"
                variant={voice.active ? "default" : "outline"}
                size="icon"
                onClick={voice.toggle}
                title={voice.active ? "Stop Voice Mode" : "Start Voice Mode"}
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
                    ? "Voice mode active — speak your task (or type)..."
                    : keys.length === 0
                      ? "Add an API key in Settings first, then describe your coding task..."
                      : "Describe a coding task for the agent..."
                }
                disabled={isRunning}
              />
              <Button type="submit" disabled={isRunning || !promptInput.trim()}>
                <Send className="h-3.5 w-3.5" />
                Send
              </Button>
            </form>
          </>
        ) : (
          <div className="pointer-events-none relative z-10 flex flex-1 flex-col items-center justify-end gap-3 p-10 text-center">
            <div className="pointer-events-auto max-w-sm space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-950/80 p-5 backdrop-blur-md">
              <h2 className="text-sm font-semibold">No active session</h2>
              <p className="text-xs text-zinc-400">
                Create a coding session to launch an isolated workspace and run tasks with Ask, Plan, or Action mode.
              </p>
              <Button onClick={handleNewSession}>
                <Plus className="h-3.5 w-3.5" />
                New Session
              </Button>
            </div>
          </div>
        )}
      </main>

      {activeSession && showWorkspacePanel && (
        <WorkspacePanel
          files={files}
          selectedPath={selectedPath}
          fileContent={fileContent}
          diffText={diffText}
          onSelectFile={handleSelectFile}
          onRefresh={() => loadWorkspace(activeSession.id)}
        />
      )}

      <ApiKeyModal
        open={keysModalOpen}
        keys={keys}
        onClose={() => setKeysModalOpen(false)}
        onUpdated={() => refreshMeta().catch(() => {})}
      />
    </div>
  );
}
