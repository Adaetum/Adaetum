import { useCallback, useState } from "react";
import { AuthRequiredError } from "./auth";
import { errorText } from "./errorText";

// useSettingsPage is the loading and saving shell shared by the AI model and embedding
// pages: it fetches the server's state, remembers whether sign-in is needed, and runs one
// action at a time (clearing the old error and notice first). `fetchState` must be a
// stable function; what each page does with the loaded state stays in the page.
export function useSettingsPage<S, Busy extends string>(fetchState: () => Promise<S>) {
  const [state, setState] = useState<S | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [needsSignIn, setNeedsSignIn] = useState(false);
  const [busy, setBusy] = useState<Busy | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const next = await fetchState();
      setState(next);
      setError(null);
      setNeedsSignIn(false);
      return next;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        setNeedsSignIn(true);
        setError("Your sign-in ended. Sign in again.");
      } else setError(errorText(err).message);
      return null;
    }
  }, [fetchState]);

  const run = async (what: Busy, action: () => Promise<void>) => {
    setBusy(what);
    setError(null);
    setNotice(null);
    try {
      await action();
    } catch (err) {
      setError(errorText(err).message);
    } finally {
      setBusy(null);
    }
  };

  return { state, error, needsSignIn, busy, notice, setNotice, load, run };
}
