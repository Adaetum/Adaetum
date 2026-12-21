import { Button, Flex, IconButton, SegmentedControl, Text, Tooltip } from "@radix-ui/themes";
import { Bot, LogOut, Monitor, Moon, PanelLeftClose, PanelLeftOpen, RefreshCw, Sun } from "lucide-react";
import { useAssistant } from "../components/assistant/AssistantProvider";
import { useToken } from "../lib/auth";
import { signOutEverything, useMe } from "../lib/session";
import type { ConnectionSummary } from "./connectionSummary";
import { ThemeMode, useThemeMode } from "./theme";
import { clearViewModeSaveFailed, setViewMode, useViewMode, useViewModeSaveFailed } from "../lib/preferences";

export function ConnectionStatus({
  connection,
  collapsed,
  refreshing,
  onRefresh,
}: {
  connection: ConnectionSummary;
  collapsed: boolean;
  refreshing: boolean;
  onRefresh: () => void;
}) {
  return (
    <Flex align="center" justify="between" gap="2">
      <Flex direction="column" title={collapsed ? `${connection.label}. ${connection.detail}` : undefined}>
        {collapsed && (
          <span className="visually-hidden" role="status">
            Connection status: {connection.label}. {connection.detail}
          </span>
        )}
        <Flex align="center" gap="2">
          <span className={`status-dot ${connection.color}`} aria-hidden />
          <Text size="2" weight="medium" className="label">{connection.label}</Text>
        </Flex>
        <Text size="1" color="gray" className="label">{connection.detail}</Text>
      </Flex>
      <Tooltip content="Refresh now">
        <IconButton size="1" variant="ghost" color="gray" aria-label="Refresh now" onClick={onRefresh} disabled={refreshing} className="label">
          <RefreshCw size={14} className={refreshing ? "spin" : undefined} />
        </IconButton>
      </Tooltip>
    </Flex>
  );
}

// The assistant is a drawer, not a page: it opens over whatever you are on.
export function AssistantToggle({ collapsed }: { collapsed: boolean }) {
  const assistant = useAssistant();
  return (
    <Button id="assistant-toggle" size="2" variant={assistant.isOpen ? "solid" : "soft"} onClick={assistant.toggle} aria-pressed={assistant.isOpen} aria-label="Assistant" title={collapsed ? "Assistant" : undefined}>
      <Bot size={16} aria-hidden /> <span className="label">Assistant{assistant.busy && !assistant.isOpen ? " · working" : ""}</span>
    </Button>
  );
}

// Only shown when a token or account is in use: an agent that asks for none has
// nothing to sign out of.
export function SignOutButton() {
  const { me } = useMe();
  // Signed in with the token, or with an account: either has something to sign out of.
  const signedIn = useToken() !== "" || Boolean(me && !me.viaToken);
  if (!signedIn) return null;
  const accountName = me && !me.viaToken ? me.name || me.email : "";
  return (
    <Button size="1" variant="ghost" color="gray" aria-label="Sign out" onClick={() => void signOutEverything()}>
      <LogOut size={14} aria-hidden /> <span className="label">Sign out{accountName ? ` ${accountName}` : ""}</span>
    </Button>
  );
}

export function SidebarToggle({ collapsed, onToggle }: { collapsed: boolean; onToggle: () => void }) {
  const text = collapsed ? "Expand the sidebar" : "Collapse the sidebar";
  return (
    <Tooltip content={text}>
      <IconButton size="1" variant="ghost" color="gray" className="sidebar-toggle" aria-label={text} onClick={onToggle}>
        {collapsed ? <PanelLeftOpen size={16} /> : <PanelLeftClose size={16} />}
      </IconButton>
    </Tooltip>
  );
}

export function ThemeSwitcher() {
  const { mode, setMode } = useThemeMode();
  return (
    <SegmentedControl.Root size="1" value={mode} onValueChange={(next) => setMode(next as ThemeMode)} aria-label="Color theme">
      <SegmentedControl.Item value="light" aria-label="Light theme"><Sun size={14} /></SegmentedControl.Item>
      <SegmentedControl.Item value="system" aria-label="System theme"><Monitor size={14} /></SegmentedControl.Item>
      <SegmentedControl.Item value="dark" aria-label="Dark theme"><Moon size={14} /></SegmentedControl.Item>
    </SegmentedControl.Root>
  );
}

export function ViewModeSwitcher() {
  const mode = useViewMode();
  const failed = useViewModeSaveFailed("sidebar");
  return (
    <>
      <SegmentedControl.Root size="1" value={mode} onValueChange={(next) => setViewMode(next as "basic" | "advanced")} aria-label="Choose Basic or Advanced view">
        <SegmentedControl.Item value="basic">Basic view</SegmentedControl.Item>
        <SegmentedControl.Item value="advanced">Advanced view</SegmentedControl.Item>
      </SegmentedControl.Root>
      {failed && <Text size="1" color="gray" role="status" aria-live="polite">Could not save this to your account. It is kept in this browser. <button type="button" onClick={clearViewModeSaveFailed}>Dismiss</button></Text>}
      <span className="visually-hidden" role="status" aria-live="polite">{mode === "basic" ? "Basic view selected." : "Advanced view selected."}</span>
    </>
  );
}
