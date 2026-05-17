import { useState } from "react";
import { ApiError } from "../../../providers/api";
import { Modal } from "../../../shared/components/Modal";
import { useCreateApp } from "../hooks";
import type { App, Provider } from "../types";

interface CreateAppModalProps {
  open:       boolean;
  onClose:    () => void;
  onCreated:  (app: App) => void;
}

const PROVIDERS: { value: Provider; label: string; disabled: boolean }[] = [
  { value: "apple",  label: "Apple App Store", disabled: false },
  { value: "google", label: "Google Play",     disabled: true  },
];

export function CreateAppModal({ open, onClose, onCreated }: CreateAppModalProps) {
  const [name,       setName]       = useState("");
  const [externalId, setExternalId] = useState("");
  const [provider,   setProvider]   = useState<Provider>("apple");
  const { mutate, loading, error }  = useCreateApp();

  const canSubmit =
    name.trim() !== "" && externalId.trim() !== "" && !loading;

  function reset() {
    setName("");
    setExternalId("");
    setProvider("apple");
  }

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!canSubmit) return;
    try {
      const app = await mutate({ name: name.trim(), externalId: externalId.trim(), provider });
      onCreated(app);
      reset();
      onClose();
    } catch {
      // error is already surfaced via the hook's `error` state
    }
  }

  const errorMessage =
    error instanceof ApiError
      ? (error.body as { error?: string } | null)?.error ?? error.message
      : error?.message;

  return (
    <Modal open={open} onClose={onClose} title="Add app">
      <form className="space-y-4" onSubmit={onSubmit}>
        <Field label="Name">
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full rounded border border-ink/20 bg-white px-3 py-2 text-ink focus:border-primary focus:outline-none"
            autoFocus
          />
        </Field>
        <Field label="External ID">
          <input
            type="text"
            value={externalId}
            onChange={(e) => setExternalId(e.target.value)}
            placeholder="389801252"
            className="w-full rounded border border-ink/20 bg-white px-3 py-2 text-ink focus:border-primary focus:outline-none"
          />
        </Field>
        <Field label="Provider">
          <select
            value={provider}
            onChange={(e) => setProvider(e.target.value as Provider)}
            className="w-full rounded border border-ink/20 bg-white px-3 py-2 text-ink focus:border-primary focus:outline-none"
          >
            {PROVIDERS.map((p) => (
              <option key={p.value} value={p.value} disabled={p.disabled}>{p.label}</option>
            ))}
          </select>
        </Field>

        {errorMessage && (
          <p className="text-sm text-error">{errorMessage}</p>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded px-3 py-2 text-ink hover:bg-ink/5"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={!canSubmit}
            className="rounded bg-primary px-4 py-2 text-light hover:opacity-90 disabled:opacity-50"
          >
            {loading ? "Creating…" : "Create"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="text-sm font-medium text-ink/80">{label}</span>
      {children}
    </label>
  );
}
