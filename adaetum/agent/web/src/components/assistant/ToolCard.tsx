import type { ToolCallMessagePartProps } from "@assistant-ui/react";
import { Badge, Button, Card, Code, Flex, Text } from "@radix-ui/themes";
import { useState } from "react";
import { StatusBadge } from "../StatusBadge";
import type { ToolCall } from "../../lib/assistantApi";
import { LaunchSummary, TOOL_LABEL, TOOL_TONE, launchSummary, toolFromProps, toolMayContainPersonalData } from "./toolCardModel";

const CODE_STYLE = { whiteSpace: "pre-wrap", display: "block", overflowWrap: "anywhere" } as const;

function ToolBadge({ launch, mutates }: { launch: LaunchSummary | null; mutates: boolean }) {
  if (launch) {
    return (
      <Badge color={launch.real ? "red" : "green"} variant="surface" size="1">
        {launch.real ? "Changes the servers" : "Practice run, changes nothing"}
      </Badge>
    );
  }
  return mutates ? <Badge color="gray" variant="surface" size="1">Changes something</Badge> : null;
}

function ToolInput({ input, launch }: { input: string; launch: LaunchSummary | null }) {
  if (input === "{}") return null;
  // A launch is explained above in plain words; the exact settings stay one click away.
  if (!launch) return <Code size="1" style={CODE_STYLE}>{input}</Code>;
  return (
    <details>
      <summary><Text size="1" color="gray">Exact settings</Text></summary>
      <Code size="1" style={CODE_STYLE}>{input}</Code>
    </details>
  );
}

function approveLabel(launch: LaunchSummary | null): string {
  if (!launch) return "Approve";
  return launch.real ? "Approve and make the change" : "Start the practice run";
}

function ApprovalActions({ launch, respond }: { launch: LaunchSummary | null; respond: ToolCallMessagePartProps["respondToApproval"] }) {
  const [deciding, setDeciding] = useState(false);
  const practice = launch !== null && !launch.real;
  const decide = async (approved: boolean) => {
    setDeciding(true);
    try {
      await respond({ approved });
    } finally {
      setDeciding(false);
    }
  };
  return (
    <Flex gap="2" align="center" wrap="wrap">
      <Button color={practice ? undefined : "red"} variant="soft" highContrast onClick={() => void decide(true)} disabled={deciding}>
        {approveLabel(launch)}
      </Button>
      <Button variant="soft" color="gray" onClick={() => void decide(false)} disabled={deciding}>Deny</Button>
      <Text size="1" color="gray">{practice ? "A practice run shows what would change and changes nothing." : "Nothing happens until you approve."}</Text>
    </Flex>
  );
}

function ToolResult({ tool }: { tool: ToolCall }) {
  if (!tool.result || tool.status === "pending") return null;
  return (
    <details>
      <summary><Text size="1" color="gray">Result</Text></summary>
      <Code size="1" style={{ ...CODE_STYLE, maxHeight: "14rem", overflow: "auto" }} tabIndex={0}>
        {tool.result}
      </Code>
    </details>
  );
}

// ToolCard is how every tool call shows in the conversation. Reading is automatic and
// only reported here; anything that changes something stops at "Waiting for you" and
// does nothing until Approve is pressed.
export function ToolCard(props: ToolCallMessagePartProps) {
  const tool = toolFromProps(props);
  const label = TOOL_LABEL[tool.name] ?? tool.name;
  const state = TOOL_TONE[tool.status];
  const input = JSON.stringify(tool.input, null, 2);
  const launch = launchSummary(tool);

  return (
    <Card size="1" style={{ borderLeft: tool.status === "pending" ? `3px solid var(--${launch?.real ? "red" : "amber"}-9)` : undefined }}>
      <Flex direction="column" gap="2">
        <Flex justify="between" align="center" gap="2" wrap="wrap">
          <Flex align="center" gap="2">
            <Text size="2" weight="medium">{launch ? launch.title : label}</Text>
            <ToolBadge launch={launch} mutates={tool.mutates} />
          </Flex>
          <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
        </Flex>
        {launch && <Text size="2" color="gray">{launch.detail}</Text>}
        {toolMayContainPersonalData(tool.name) && <Text size="1" color="gray">Logs may contain personal data.</Text>}
        <ToolInput input={input} launch={launch} />
        {tool.status === "pending" && <ApprovalActions launch={launch} respond={props.respondToApproval} />}
        <ToolResult tool={tool} />
      </Flex>
    </Card>
  );
}
