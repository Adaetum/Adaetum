import { Throbber } from "../components/Throbber";
import { Button, Callout, Flex, Text } from "@radix-ui/themes";
import { Activity, TriangleAlert } from "lucide-react";
import { ReactNode, useEffect, useState } from "react";
import { Report } from "../api";
import { useConnection } from "../lib/connection";
import { useAssistant } from "../components/assistant/AssistantProvider";
import { AppLocation } from "./routes";
import { summarizeConnection } from "./connectionSummary";
import { AssistantToggle, ConnectionStatus, SidebarToggle, SignOutButton, ThemeSwitcher, ViewModeSwitcher } from "./SidebarFooter";
import { SidebarNav } from "./SidebarNav";
import { useSidebarCollapsed } from "./useSidebarCollapsed";
import { useNow } from "./useReport";
import { landingPath } from "./routes";
import { useViewMode } from "../lib/preferences";
import { useMe } from "../lib/session";
import { subscribeAuthRequired } from "../lib/auth";
import { errorText } from "../lib/errorText";
import { Login } from "../pages/Login";

interface ShellProps {
  report: Report | null;
  error: string | null;
  refreshing: boolean;
  updatedAt: number | null;
  refresh: () => void;
  location: AppLocation;
  intervalMs: number;
  // The agent is asking for a token: show only the brand, since nothing else is
  // available yet and a "Live" indicator would be misleading.
  locked?: boolean;
  // The agent answering is the cluster agent, which has no host report: its freshness
  // comes from the connection check instead.
  clusterOnly?: boolean;
  children: ReactNode;
}

export function Shell({ report, error, refreshing, updatedAt, refresh, location, intervalMs, locked = false, clusterOnly = false, children }: ShellProps) {
  const [needsSignIn, setNeedsSignIn] = useState(false);
  useEffect(() => subscribeAuthRequired(() => setNeedsSignIn(true)), []);
  const shellState = useShellState({ error, updatedAt, location, intervalMs, clusterOnly, refresh });
  const { collapsed, toggleSidebar, connection, refreshAll } = shellState;
  const { assistant, meLoading } = shellState;
  return (
    <div className="shell" data-collapsed={collapsed}>
      <a
        className="skip-link"
        href="#main"
        onClick={(event) => {
          event.preventDefault();
          document.getElementById("main")?.focus();
        }}
      >
        Skip to main content
      </a>
      <Throbber />
      <aside className="sidebar">
        <Flex align="center" gap="3" className="brand">
          <div className="brand-mark" aria-hidden><Activity size={18} /></div>
          <Text size="4" weight="bold" className="label">Adaetum</Text>
        </Flex>

        {!locked && !(meLoading && !location.hasExplicitHash) && <SidebarNav location={shellState.navLocation} collapsed={collapsed} />}
        <Flex direction="column" gap="3" className="sidebar-footer">
          {!locked && <ConnectionStatus connection={connection} collapsed={collapsed} refreshing={refreshing} onRefresh={refreshAll} />}
          {!locked && <AssistantToggle collapsed={collapsed} />}
          {!locked && <div className="label"><ViewModeSwitcher /></div>}
          <div className="label"><ThemeSwitcher /></div>
          <SignOutButton />
          <SidebarToggle collapsed={collapsed} onToggle={toggleSidebar} />
        </Flex>
      </aside>
      <main className="content" id="main" tabIndex={-1}>
        {needsSignIn ? (
          <>
            <Text role="status" mb="4">Your sign-in ended. Sign in again.</Text>
            <Login rejected={true} onSignedIn={() => { setNeedsSignIn(false); refresh(); }} />
          </>
        ) : (
          <>
            {error && report && <StaleBanner error={error} clusterUnreachable={shellState.clusterUnreachable} onRetry={refresh} />}
            {children}
          </>
        )}
      </main>
    </div>
  );
}

function useShellState({ error, updatedAt, location, intervalMs, clusterOnly, refresh }: Pick<ShellProps, "error" | "updatedAt" | "location" | "intervalMs" | "clusterOnly" | "refresh">) {
  const now = useNow();
  const mode = useViewMode();
  const { loading: meLoading } = useMe();
  const navPath = landingPath(location.hasExplicitHash, mode) ?? location.path;
  const navLocation = navPath === location.path ? location : { ...location, path: navPath };
  const assistant = useAssistant();
  const link = useConnection(intervalMs);
  const updated = clusterOnly ? link.checkedAt : updatedAt;
  const ageSeconds = updated ? Math.max(0, Math.floor((now - updated) / 1000)) : null;
  const connection = summarizeConnection({
    offline: (!clusterOnly && Boolean(error)) || link.offline,
    hostOnly: link.connection?.role === "host" && link.connection.cluster === "unreachable",
    stale: ageSeconds !== null && ageSeconds * 1000 > intervalMs * 2,
    ageSeconds,
    role: link.connection?.role,
  });
  const { collapsed, toggle: toggleSidebar } = useSidebarCollapsed(assistant.docked);
  const refreshAll = () => {
    refresh();
    link.refresh();
  };
  return { collapsed, toggleSidebar, connection, refreshAll, assistant, meLoading, navLocation, clusterUnreachable: link.connection?.role === "host" && link.connection.cluster === "unreachable" };
}

function StaleBanner({ error, clusterUnreachable, onRetry }: { error: string; clusterUnreachable: boolean; onRetry: () => void }) {
  const formatted = errorText(error);
  return (
    <Callout.Root color="amber" size="1" mb="4" role="status" className="stale-banner">
      <Callout.Icon><TriangleAlert size={16} /></Callout.Icon>
      <Callout.Text>
        Showing the last successful report. {formatted.message}
        {clusterUnreachable && " The cluster view is unavailable here; open the Adaetum server helper on the cluster to see it."}
        <Button size="1" variant="soft" ml="2" onClick={onRetry}>Retry</Button>
        {formatted.technicalDetail && <details><summary>Technical detail</summary><Text as="p" size="1">{formatted.technicalDetail}</Text></details>}
      </Callout.Text>
    </Callout.Root>
  );
}
