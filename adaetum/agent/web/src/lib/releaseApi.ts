import { authedFetch } from "./auth";

export interface Binary { url: string; sha256: string }
export interface ReleaseCheck {
  current: string;
  updateAvailable: boolean;
  manifestHash: string;
  release: { version: string; source_commit: string; images: Record<string, string>; binaries: Record<string, Binary> };
}

export interface UpdateSettings {
  channel: "stable" | "beta";
  mode: "manual" | "notify" | "auto";
  checkedAt?: string;
  updateAvailable?: boolean;
  latest?: string;
  error?: string;
  proposal?: { version: string; url: string };
}

export const modeText = {
  manual: "Manual: only check when I press the button.",
  notify: "Notify: check every few hours and tell me when an update is available.",
  auto: "Automatic: check every few hours and open the update pull request for me. You still review and merge it.",
};

export const errorMessage = (err: unknown) => err instanceof Error ? err.message : String(err);

// A failed response's body is the agent's own message; fall back to the status.
export async function failIfNotOk(response: Response) {
  if (!response.ok) throw new Error((await response.text()).trim() || `Request failed (${response.status})`);
}

export async function fetchUpdateSettings(): Promise<UpdateSettings | null> {
  const response = await authedFetch("/api/v1/releases/settings");
  if (!response.ok) return null;
  return await response.json() as UpdateSettings;
}

export async function putUpdateSettings(settings: UpdateSettings, change: Partial<Pick<UpdateSettings, "channel" | "mode">>): Promise<UpdateSettings> {
  const response = await authedFetch("/api/v1/releases/settings", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ channel: settings.channel, mode: settings.mode, ...change }) });
  await failIfNotOk(response);
  return await response.json() as UpdateSettings;
}

export async function fetchLatestRelease(channel: string): Promise<ReleaseCheck> {
  const response = await authedFetch(`/api/v1/releases/latest?channel=${channel}`);
  await failIfNotOk(response);
  return await response.json() as ReleaseCheck;
}

export async function postProposal(channel: string, release: ReleaseCheck): Promise<string> {
  const response = await authedFetch("/api/v1/releases/proposals", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ channel, version: release.release.version, manifestHash: release.manifestHash }) });
  await failIfNotOk(response);
  return (await response.json() as { url: string }).url;
}

// The existing rehearsal-first Ansible form, pre-filled with the release's host agent.
export function hostUpdatePreview(release: ReleaseCheck, arch: string, includeAuth: boolean, eligible: string[]) {
  const agent = release.release.binaries[`adaetum-agent-linux-${arch}`];
  const auth = release.release.binaries[`adaetum-auth-linux-${arch}`];
  const query = new URLSearchParams({ playbook: "host-agent", limit: eligible.join(","), host_agent_binary_url: agent.url, host_agent_binary_checksum: `sha256:${agent.sha256}` });
  if (includeAuth) {
    query.set("host_agent_auth_enabled", "true");
    query.set("host_agent_auth_binary_url", auth.url);
    query.set("host_agent_auth_binary_checksum", `sha256:${auth.sha256}`);
  }
  return `#/automation?${query.toString()}`;
}
