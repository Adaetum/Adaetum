import { FormEvent, useState } from "react";
import { AccountChoice, CloudflareAccount, StorageRequest, StorageResult, chooseStorage, removeStorage } from "../../lib/backupsApi";

type Tier = "scheduled" | "sync";

function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

// Removing a tier's storage: either a pull request to merge first, or the credentials set aside.
export function useStorageRemoval(tier: Tier, onDone: () => void) {
  const [removing, setRemoving] = useState(false);
  const [removal, setRemoval] = useState<{ step: "merge" | "removed"; proposalUrl?: string } | null>(null);
  const [removeError, setRemoveError] = useState<string | null>(null);
  async function remove() {
    setRemoving(true);
    setRemoveError(null);
    try {
      setRemoval(await removeStorage(tier));
      onDone();
    } catch (err) {
      setRemoveError(messageOf(err));
    } finally {
      setRemoving(false);
    }
  }
  return { removing, removal, removeError, remove };
}

// Choosing storage for a tier: the form, the optional Cloudflare account pick, and the result.
export function useStorageSetup(tier: Tier, onDone: () => void) {
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState<StorageRequest>({ tier, provider: "r2" });
  const [accounts, setAccounts] = useState<CloudflareAccount[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<StorageResult | null>(null);
  const set = (patch: Partial<StorageRequest>) => setForm({ ...form, ...patch });
  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      setDone(await chooseStorage(form.same ? { tier, same: true } : form));
      setForm({ tier, provider: "r2" });
      onDone();
    } catch (err) {
      if (err instanceof AccountChoice) setAccounts(err.accounts);
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  }
  const cancel = () => {
    setOpen(false);
    setError(null);
    setForm({ tier, provider: "r2" });
  };
  return { open, setOpen, form, setForm, set, accounts, busy, error, done, submit, cancel };
}
