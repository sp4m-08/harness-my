import { useEffect, useState } from "react";
import { KeyRound, Loader2, RefreshCw, Sparkles, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DropdownSelect } from "@/components/ui/dropdown-select";
import { api } from "@/lib/api";
import type { APIKeyMeta, ProviderPreset } from "@/lib/types";

interface ApiKeyModalProps {
  open: boolean;
  keys: APIKeyMeta[];
  presets: ProviderPreset[];
  hasActiveSession?: boolean;
  onClose: () => void;
  onUpdated: () => void;
  onUseModel?: (provider: string, modelId: string) => void;
  onModelsFetched?: (provider: string, models: string[]) => void;
}

export function ApiKeyModal({
  open,
  keys,
  presets,
  hasActiveSession,
  onClose,
  onUpdated,
  onUseModel,
  onModelsFetched,
}: ApiKeyModalProps) {
  const [selectedPreset, setSelectedPreset] = useState("openrouter");
  const [customProvider, setCustomProvider] = useState("");
  const [baseURL, setBaseURL] = useState("https://openrouter.ai/api/v1");
  const [apiFormat, setApiFormat] = useState<"openai" | "anthropic">("openai");
  const [apiKey, setApiKey] = useState("");
  const [customModelProvider, setCustomModelProvider] = useState("");
  const [customModel, setCustomModel] = useState("");
  const [saving, setSaving] = useState(false);
  const [loadingModelsFor, setLoadingModelsFor] = useState<string | null>(null);
  const [fetchedFor, setFetchedFor] = useState<{
    provider: string;
    models: string[];
  } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const activePreset = presets.find((p) => p.id === selectedPreset) ?? null;
  const isCustom = selectedPreset === "__custom__";
  const effectiveProvider = isCustom
    ? customProvider.trim().toLowerCase()
    : selectedPreset;

  const effectiveCustomModelProvider =
    keys.some((k) => k.provider === customModelProvider)
      ? customModelProvider
      : keys.some((k) => k.provider === effectiveProvider)
        ? effectiveProvider
        : (keys[0]?.provider ?? "");

  const matchingCustomPreset = isCustom
    ? presets.find((p) => p.id === customProvider.trim().toLowerCase())
    : undefined;
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  const handlePresetChange = (val: string) => {
    setSelectedPreset(val);
    setError(null);
    if (val === "__custom__") {
      setBaseURL("");
      setApiFormat("openai");
      return;
    }
    const found = presets.find((p) => p.id === val);
    if (found) {
      setBaseURL(found.default_base_url);
      setApiFormat(found.api_format);
    }
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!effectiveProvider) {
      setError("Enter a provider name (e.g. my-proxy, freebuff, opencode).");
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await api.upsertKey(effectiveProvider, apiKey, baseURL.trim(), apiFormat);
      setApiKey("");
      onUpdated();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to save key");
    } finally {
      setSaving(false);
    }
  };

  const remove = async (prov: string) => {
    await api.deleteKey(prov);
    if (fetchedFor?.provider === prov) setFetchedFor(null);
    onUpdated();
  };

  const loadModels = async (prov: string) => {
    setLoadingModelsFor(prov);
    setError(null);
    try {
      const res = await api.listProviderModels(prov);
      setFetchedFor({ provider: prov, models: res.models });
      onModelsFetched?.(prov, res.models);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : `Failed to fetch models for ${prov}`,
      );
    } finally {
      setLoadingModelsFor(null);
    }
  };

  return (
    <div
      data-open={open}
      aria-hidden={!open}
      className="modal-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="modal-surface flex max-h-[88vh] w-full max-w-lg flex-col rounded-2xl border border-zinc-800 bg-zinc-950 p-5 shadow-2xl">
        <div className="mb-3 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <KeyRound className="h-4 w-4 text-zinc-300" />
            <h2 className="text-sm font-semibold">API Keys & Providers (BYOK)</h2>
          </div>
          <Button variant="ghost" size="icon" onClick={onClose}>
            <X className="h-4 w-4" />
          </Button>
        </div>

        <p className="mb-3 text-xs text-zinc-400">
          Add any provider key (OpenRouter, OpenAI, Anthropic, OpenCode Zen, Gemini, Groq, Freebuff, Ollama, or any custom endpoint). Keys are encrypted with AES-256-GCM at rest.
        </p>

        {error && (
          <div className="mb-3 rounded-lg border border-red-900/70 bg-red-950/40 px-3 py-2 text-xs text-red-300">
            {error}
          </div>
        )}

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto pr-1">
          <div className="space-y-2">
            {keys.length === 0 ? (
              <div className="rounded-lg border border-dashed border-zinc-800 p-3 text-xs text-zinc-500">
                No provider keys saved yet.
              </div>
            ) : (
              keys.map((k) => (
                <div
                  key={k.provider}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-800 bg-zinc-900/60 px-3 py-2 text-xs"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="font-medium capitalize text-zinc-100">
                        {k.provider}
                      </span>
                      <span className="font-mono text-[11px] text-zinc-400">
                        {k.key_hint}
                      </span>
                      {k.api_format && (
                        <span className="rounded border border-zinc-700 px-1.5 py-0.5 text-[10px] text-zinc-400">
                          {k.api_format}
                        </span>
                      )}
                    </div>
                    {k.base_url && (
                      <div className="truncate font-mono text-[10px] text-zinc-500">
                        {k.base_url}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center gap-1">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-7 px-2 text-[11px]"
                      disabled={loadingModelsFor === k.provider}
                      onClick={() => void loadModels(k.provider)}
                      title="Fetch available models from this endpoint"
                    >
                      {loadingModelsFor === k.provider ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <RefreshCw className="h-3 w-3" />
                      )}
                      Models
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="h-7 w-7 p-0"
                      onClick={() => void remove(k.provider)}
                      title="Delete key"
                    >
                      <Trash2 className="h-3.5 w-3.5 text-red-400" />
                    </Button>
                  </div>
                </div>
              ))
            )}
          </div>

          {fetchedFor && (
            <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-900/40 p-3">
              <div className="flex items-center justify-between text-[11px] text-zinc-300">
                <span>
                  Loaded {fetchedFor.models.length} models from{" "}
                  <strong className="capitalize">{fetchedFor.provider}</strong>
                </span>
                <button
                  type="button"
                  onClick={() => setFetchedFor(null)}
                  className="text-zinc-500 hover:text-zinc-200"
                >
                  Hide
                </button>
              </div>
              {fetchedFor.models.length === 0 ? (
                <div className="text-[11px] text-zinc-500">
                  Endpoint returned an empty model list. Enter any model ID below.
                </div>
              ) : (
                <div className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto">
                  {fetchedFor.models.slice(0, 60).map((m) => (
                    <button
                      key={m}
                      type="button"
                      disabled={!hasActiveSession}
                      onClick={() => {
                        onUseModel?.(fetchedFor.provider, m);
                        onClose();
                      }}
                      className="rounded-md border border-zinc-800 bg-zinc-950 px-2 py-1 font-mono text-[10px] text-zinc-300 transition-colors hover:border-zinc-600 hover:text-white disabled:cursor-default disabled:opacity-60"
                      title={
                        hasActiveSession
                          ? `Use ${m} in current session`
                          : "Create/open a session to select"
                      }
                    >
                      {m}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          {hasActiveSession && keys.length > 0 && onUseModel && (
            <div className="space-y-1.5 rounded-xl border border-zinc-800/80 bg-zinc-900/30 p-3">
              <div className="flex items-center gap-1.5 text-[11px] font-medium text-zinc-300">
                <Sparkles className="h-3.5 w-3.5 text-zinc-400" />
                Use any custom Model ID with a saved provider
              </div>
              <div className="flex gap-2">
                <DropdownSelect
                  ariaLabel="Saved provider"
                  value={effectiveCustomModelProvider}
                  onChange={(val) => setCustomModelProvider(val)}
                  options={keys.map((k) => ({ value: k.provider, label: k.provider }))}
                  className="w-36 shrink-0"
                  menuClassName="w-44"
                />
                <Input
                  value={customModel}
                  onChange={(e) => setCustomModel(e.target.value)}
                  placeholder="e.g. claude-sonnet-4-20250514, big-pickle..."
                  className="h-7 font-mono text-xs"
                />
                <Button
                  type="button"
                  size="sm"
                  className="h-7 shrink-0"
                  disabled={!customModel.trim() || !effectiveCustomModelProvider}
                  onClick={() => {
                    onUseModel(effectiveCustomModelProvider, customModel.trim());
                    setCustomModel("");
                    onClose();
                  }}
                >
                  Use
                </Button>
              </div>
            </div>
          )}

          <form onSubmit={save} className="space-y-3 border-t border-zinc-800/80 pt-3">
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs text-zinc-400">Provider</label>
                <DropdownSelect
                  ariaLabel="Provider"
                  value={selectedPreset}
                  onChange={handlePresetChange}
                  options={[
                    ...presets.map((p) => ({ value: p.id, label: p.name })),
                    { value: "__custom__", label: "Custom Provider..." },
                  ]}
                  menuClassName="w-60"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs text-zinc-400">API Format</label>
                <DropdownSelect
                  ariaLabel="API Format"
                  value={apiFormat}
                  onChange={(v) => setApiFormat(v as "openai" | "anthropic")}
                  options={[
                    { value: "openai", label: "OpenAI-Compatible (/chat/completions)" },
                    { value: "anthropic", label: "Anthropic Messages (/messages)" },
                  ]}
                  menuClassName="w-64"
                />
              </div>
            </div>

            {isCustom && (
              <div>
                <label className="mb-1 block text-xs text-zinc-400">
                  Provider Name / ID
                </label>
                <Input
                  value={customProvider}
                  onChange={(e) => {
                    const val = e.target.value;
                    setCustomProvider(val);
                    const matched = presets.find(
                      (p) => p.id === val.trim().toLowerCase(),
                    );
                    if (matched && !baseURL.trim()) {
                      setBaseURL(matched.default_base_url);
                      setApiFormat(matched.api_format);
                    }
                  }}
                  placeholder="e.g. freebuff, opencode, mistral, my-proxy"
                  required
                />
              </div>
            )}

            <div>
              <label className="mb-1 block text-xs text-zinc-400">
                Base URL
              </label>
              <Input
                value={baseURL}
                onChange={(e) => setBaseURL(e.target.value)}
                placeholder="https://api.example.com/v1"
                required
                className="font-mono text-xs"
              />
              {matchingCustomPreset &&
                baseURL.trim().replace(/\/+$/, "") !==
                  matchingCustomPreset.default_base_url && (
                  <button
                    type="button"
                    onClick={() => {
                      setBaseURL(matchingCustomPreset.default_base_url);
                      setApiFormat(matchingCustomPreset.api_format);
                    }}
                    className="mt-1 text-[11px] text-zinc-400 underline decoration-zinc-600 underline-offset-2 hover:text-zinc-200"
                  >
                    Use {matchingCustomPreset.name} API endpoint:{" "}
                    <span className="font-mono">
                      {matchingCustomPreset.default_base_url}
                    </span>
                  </button>
                )}
            </div>

            <div>
              <label className="mb-1 block text-xs text-zinc-400">API Key</label>
              <Input
                type="password"
                placeholder={activePreset?.placeholder ?? "sk-..."}
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                required
              />
            </div>

            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={onClose}>
                Close
              </Button>
              <Button type="submit" disabled={saving || !apiKey.trim()}>
                {saving ? "Encrypting..." : "Save Key"}
              </Button>
            </div>
          </form>
        </div>
      </div>
    </div>
  );
}
