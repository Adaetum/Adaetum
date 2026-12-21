import { useEffect, useState } from "react";
import { ReleaseCheck, UpdateSettings, errorMessage, fetchLatestRelease, fetchUpdateSettings, postProposal, putUpdateSettings } from "../lib/releaseApi";

// State and actions behind the release card. Checking is read-only; proposing opens a
// pull request and is only reachable after the operator confirms.
export function useReleaseCard() {
  const [channel, setChannel] = useState(() => localStorage.getItem("adaetum-release-channel") === "beta" ? "beta" : "stable");
  // The saved choice lives on the cluster agent so every operator sees the same one.
  // A host agent has no such route; the card then falls back to the manual controls.
  const [settings, setSettings] = useState<UpdateSettings | null>(null);
  const [settingsError, setSettingsError] = useState("");
  const [release, setRelease] = useState<ReleaseCheck | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [proposalURL, setProposalURL] = useState("");
  // Host update choices survive a cleared check, as the operator already picked them.
  const [arch, setArch] = useState("amd64");
  const [includeAuth, setIncludeAuth] = useState(false);

  useEffect(() => {
    fetchUpdateSettings().then((loaded) => {
      if (!loaded) return;
      setSettings(loaded);
      setChannel(loaded.channel);
    }).catch(() => undefined);
  }, []);

  function forgetCheck() {
    setRelease(null); setError(""); setProposalURL("");
  }

  async function saveSettings(change: Partial<Pick<UpdateSettings, "channel" | "mode">>) {
    if (!settings) return;
    setSettingsError("");
    try {
      const saved = await putUpdateSettings(settings, change);
      setSettings(saved);
      setChannel(saved.channel);
      forgetCheck();
    } catch (err) { setSettingsError(errorMessage(err)); }
  }

  function chooseChannel(value: string) {
    if (settings) { void saveSettings({ channel: value as UpdateSettings["channel"] }); return; }
    localStorage.setItem("adaetum-release-channel", value);
    setChannel(value);
    forgetCheck();
  }

  async function check() {
    setBusy(true); setError(""); setProposalURL("");
    try {
      setRelease(await fetchLatestRelease(channel));
    } catch (err) { setError(errorMessage(err)); }
    finally { setBusy(false); }
  }

  async function propose() {
    if (!release) return;
    setBusy(true); setError("");
    try {
      setProposalURL(await postProposal(channel, release));
    } catch (err) { setError(errorMessage(err)); }
    finally { setBusy(false); setConfirming(false); }
  }

  return { channel, settings, settingsError, release, error, busy, confirming, setConfirming, proposalURL, arch, setArch, includeAuth, setIncludeAuth, saveSettings, chooseChannel, check, propose };
}
