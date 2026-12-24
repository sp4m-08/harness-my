import type {
  APIKeyMeta,
  ApprovalItem,
  FSBrowseResult,
  FSInfo,
  Registry,
  Session,
  StoredMessage,
  ToolCallItem,
  UsageTotals,
  User,
  WorkspaceFileNode,
} from "./types";

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data as T;
}

export const api = {
  getRegistry: () => req<Registry>("/api/registry"),
  me: () => req<{ user: User; local_mode?: boolean }>("/api/auth/me"),
  register: (email: string, password: string) =>
    req<{ user: User }>("/api/auth/register", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),
  login: (email: string, password: string) =>
    req<{ user: User }>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),
  logout: () => req<{ ok: boolean }>("/api/auth/logout", { method: "POST" }),

  listKeys: () => req<{ keys: APIKeyMeta[] }>("/api/keys"),
  upsertKey: (
    provider: string,
    api_key: string,
    base_url?: string,
    api_format?: string,
  ) =>
    req<{
      provider: string;
      base_url: string;
      api_format: string;
      key_hint: string;
    }>("/api/keys", {
      method: "PUT",
      body: JSON.stringify({ provider, api_key, base_url, api_format }),
    }),
  deleteKey: (provider: string) =>
    req<{ ok: boolean }>(`/api/keys/${encodeURIComponent(provider)}`, {
      method: "DELETE",
    }),
  listProviderModels: (provider: string) =>
    req<{ provider: string; models: string[] }>(
      `/api/keys/${encodeURIComponent(provider)}/models`,
    ),

  listSessions: () => req<{ sessions: Session[] }>("/api/sessions"),
  createSession: (payload: Partial<Session>) =>
    req<{ session: Session }>("/api/sessions", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  getSession: (id: string) =>
    req<{
      session: Session;
      messages: StoredMessage[];
      tool_calls: ToolCallItem[];
      approvals: ApprovalItem[];
      usage: UsageTotals;
    }>(`/api/sessions/${id}`),
  updateSession: (id: string, payload: Partial<Session>) =>
    req<{ session: Session }>(`/api/sessions/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteSession: (id: string) =>
    req<{ ok: boolean }>(`/api/sessions/${id}`, { method: "DELETE" }),

  sendMessage: (id: string, content: string) =>
    req<{ ok: boolean }>(`/api/sessions/${id}/messages`, {
      method: "POST",
      body: JSON.stringify({ content }),
    }),
  stopRun: (id: string) =>
    req<{ stopped: boolean }>(`/api/sessions/${id}/stop`, { method: "POST" }),
  decideApproval: (
    sessionId: string,
    approvalId: string,
    decision: "approved" | "rejected",
  ) =>
    req<{ approval: ApprovalItem }>(
      `/api/sessions/${sessionId}/approvals/${approvalId}`,
      {
        method: "POST",
        body: JSON.stringify({ decision }),
      },
    ),

  listFiles: (id: string) =>
    req<{ files: WorkspaceFileNode[] }>(`/api/sessions/${id}/files`),
  readFile: (id: string, path: string) =>
    req<{ path: string; content: string }>(
      `/api/sessions/${id}/files/content?path=${encodeURIComponent(path)}`,
    ),
  getDiff: (id: string) => req<{ diff: string }>(`/api/sessions/${id}/diff`),
  capturePreview: (id: string, path: string) =>
    req<{ image_url: string }>(`/api/sessions/${id}/preview/capture`, {
      method: "POST",
      body: JSON.stringify({ path }),
    }),
  fsInfo: () => req<FSInfo>("/api/fs/info"),
  browseFS: (path?: string) =>
    req<FSBrowseResult>(
      `/api/fs/browse${path ? `?path=${encodeURIComponent(path)}` : ""}`,
    ),
  pickDirectory: () =>
    req<{ supported: boolean; path: string }>("/api/fs/pick-directory", {
      method: "POST",
    }),
};
