import { useState } from "react";
import { KeyRound, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DropdownSelect } from "@/components/ui/dropdown-select";
import { api } from "@/lib/api";
import type { APIKeyMeta } from "@/lib/types";

interface ApiKeyModalProps {
  open: boolean;
  keys: APIKeyMeta[];
  onClose: () => void;
  onUpdated: () => void;
}

export function ApiKeyModal({ open, keys, onClose, onUpdated }: ApiKeyModalProps) {
  const [provider, setProvider] = useState("openrouter");
  const [apiKey, setApiKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await api.upsertKey(provider, apiKey);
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
    onUpdated();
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
      <div className="modal-surface w-full max-w-md rounded-2xl border border-zinc-800 bg-zinc-950 p-5 shadow-2xl">
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <KeyRound className="h-4 w-4 text-zinc-300" />
            <h2 className="text-sm font-semibold">API Keys (Encrypted at Rest)</h2>
          </div>
          <Button variant="ghost" size="icon" onClick={onClose}>
            <X className="h-4 w-4" />
          </Button>
        </div>

        <p className="mb-4 text-xs text-zinc-400">
          Your keys are encrypted with AES-256-GCM in PostgreSQL and never logged or mounted inside sandbox containers.
        </p>

        <div className="mb-4 space-y-2">
          {keys.length === 0 ? (
            <div className="rounded-lg border border-dashed border-zinc-800 p-3 text-xs text-zinc-500">
              No provider keys saved yet.
            </div>
          ) : (
            keys.map((k) => (
              <div
                key={k.provider}
                className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-900/60 px-3 py-2 text-xs"
              >
                <div>
                  <span className="font-medium capitalize text-zinc-100">{k.provider}</span>
                  <span className="ml-2 font-mono text-zinc-400">{k.key_hint}</span>
                </div>
                <Button variant="ghost" size="sm" onClick={() => remove(k.provider)}>
                  <Trash2 className="h-3.5 w-3.5 text-red-400" />
                </Button>
              </div>
            ))
          )}
        </div>

        <form onSubmit={save} className="space-y-3">
          <div>
            <label className="mb-1 block text-xs text-zinc-400">Provider</label>
            <DropdownSelect
              ariaLabel="Provider"
              value={provider}
              onChange={setProvider}
              options={[
                { value: "openrouter", label: "OpenRouter" },
                { value: "openai", label: "OpenAI-Compatible" },
              ]}
              menuClassName="w-full"
            />
          </div>
          <div>
            <label className="mb-1 block text-xs text-zinc-400">API Key</label>
            <Input
              type="password"
              placeholder="sk-or-v1-..."
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              required
            />
          </div>
          {error && <div className="text-xs text-red-400">{error}</div>}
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
  );
}
