import type { ToolCallMessagePartProps } from "@assistant-ui/react";
import type { ToolCall } from "../../lib/assistantApi";
import type { Item } from "../../lib/assistantApi";
import type { ToolArtifact } from "../../lib/assistantMessages";
import { Tone } from "../../lib/status";

// What each tool does, in the words the page uses elsewhere.
export const TOOL_LABEL: Record<string, string> = {
  search_tools: "Look for a tool",
  get_cluster: "Check the cluster",
  list_playbooks: "List playbooks",
  list_playbook_runs: "List recent launches",
  get_playbook_run: "Read a playbook's output",
  search_apps: "Search for an app",
  preview_app_install: "Preview adding an app",
  get_security_settings: "Read the security settings",
  launch_playbook: "Launch a playbook",
  cancel_playbook_run: "Stop the running playbook",
  run_host_command: "Run a command directly on a server",
  create_join_token: "Make a join token",
  approve_host: "Approve a machine",
  set_security_setting: "Change a security setting",
  remember: "Remember something",
  recall: "Look through memory",
  forget: "Forget a memory",
};

export function hasReadTool(items: readonly Item[]): boolean {
  return items.some((item) => item.kind === "tool" && item.tool !== undefined && !item.tool.mutates);
}

export function toolMayContainPersonalData(name: string): boolean {
  return name === "read_pod_logs";
}

export const TOOL_TONE: Record<ToolCall["status"], { label: string; tone: Tone }> = {
  pending: { label: "Waiting for you", tone: "amber" },
  running: { label: "Running", tone: "blue" },
  done: { label: "Done", tone: "green" },
  error: { label: "Failed", tone: "red" },
  denied: { label: "Not approved", tone: "gray" },
};

// launchSummary describes a playbook launch in words a non-expert can act on. The
// rehearse flag is read the same way the agent reads it: anything but an explicit
// `false` is a practice run, so the page can never call a real run harmless.
export function launchSummary(tool: ToolCall): { real: boolean; title: string; detail: string } | null {
  if (tool.name !== "launch_playbook" || typeof tool.input !== "object" || tool.input === null) return null;
  const input = tool.input as { playbook?: unknown; servers?: unknown; rehearse?: unknown };
  const real = input.rehearse === false;
  const playbook = typeof input.playbook === "string" ? input.playbook : "a playbook";
  const servers = typeof input.servers === "string" && input.servers ? input.servers : "the chosen servers";
  return {
    real,
    title: real ? "Make the change for real" : "Practice run first",
    detail: real ? `This will run “${playbook}” on ${servers} and change them.` : `This will try “${playbook}” on ${servers} without changing anything, so you can see what it would do.`,
  };
}

// The agent's own status for a call, recovered from what the chat library holds.
function statusOf(props: ToolCallMessagePartProps): ToolCall["status"] {
  const approval = props.approval;
  if (approval && approval.approved === undefined && !approval.resolution) return "pending";
  if (approval?.approved === false) return "denied";
  if (props.result !== undefined) return props.isError ? "error" : "done";
  return "running";
}

export type LaunchSummary = NonNullable<ReturnType<typeof launchSummary>>;

// toolFromProps rebuilds the agent's view of a call from what the chat library holds.
export function toolFromProps(props: ToolCallMessagePartProps): ToolCall {
  return {
    id: props.toolCallId,
    name: props.toolName,
    input: props.args,
    mutates: (props.artifact as ToolArtifact | undefined)?.mutates ?? false,
    status: statusOf(props),
    result: resultText(props.result),
  };
}

function resultText(result: unknown): string | undefined {
  if (typeof result === "string") return result;
  return result === undefined ? undefined : JSON.stringify(result);
}
