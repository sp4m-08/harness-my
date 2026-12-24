export interface ModelSpec {
  id: string;
  provider: string;
  display_name: string;
  tier: "free" | "paid";
  context_window: number;
  supports_tools: boolean;
  supports_reasoning: boolean;
  reasoning_efforts?: string[];
}

export interface ModeSpec {
  name: "ask" | "plan" | "action";
  description: string;
  allowed_permissions: string[];
  require_approval_for: string[];
  require_plan_approval: boolean;
}

export interface ProviderPreset {
  id: string;
  name: string;
  default_base_url: string;
  api_format: "openai" | "anthropic";
  placeholder: string;
}

export interface Registry {
  models: ModelSpec[];
  modes: ModeSpec[];
  providers?: ProviderPreset[];
}

export interface User {
  id: string;
  email: string;
  created_at: string;
}

export interface APIKeyMeta {
  provider: string;
  base_url?: string;
  api_format?: string;
  key_hint: string;
  updated_at: string;
}

export interface Session {
  id: string;
  user_id: string;
  title: string;
  provider: string;
  model_id: string;
  mode: "ask" | "plan" | "action";
  reasoning_effort?: string;
  ponytail_level: "full" | "lite" | "ultra" | "off";
  auto_approve: boolean;
  workspace_path?: string;
  status: string;
  summary?: string;
  created_at: string;
  updated_at: string;
}

export interface StoredToolCallRef {
  id: string;
  name: string;
  arguments: unknown;
}

export interface StoredMessage {
  id: string;
  session_id: string;
  seq: number;
  role: "system" | "user" | "assistant" | "tool";
  content: string;
  reasoning_content?: string;
  tool_calls?: StoredToolCallRef[];
  tool_call_id?: string;
  created_at: string;
}

export interface ToolCallItem {
  id: string;
  call_id: string;
  tool_name: string;
  arguments: unknown;
  permission_level: string;
  status: string;
  output?: string;
  is_truncated?: boolean;
  duration_ms?: number;
}

export interface ApprovalItem {
  id: string;
  approval_type: "tool_call" | "plan";
  payload: {
    call_id?: string;
    tool_name?: string;
    arguments?: unknown;
    permission?: string;
    plan_text?: string;
  };
  decision: "pending" | "approved" | "rejected";
}

export interface UsageTotals {
  prompt_tokens: number;
  completion_tokens: number;
  reasoning_tokens: number;
  total_tokens: number;
  saved_tokens?: number;
  context_pct?: number;
}

export interface WorkspaceFileNode {
  path: string;
  is_dir: boolean;
  size: number;
  mod_time?: number;
}

export interface FSInfo {
  allow_host_picker: boolean;
  native_picker: boolean;
  user_workspaces_root: string;
  data_dir: string;
  database_driver: string;
  sandbox_mode: string;
}

export interface FSBrowseResult {
  current: string;
  parent: string;
  dirs: { name: string; path: string }[];
  shortcuts: { label: string; path: string }[];
}
