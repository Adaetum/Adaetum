import { Button, Callout, Card, Code, Flex, Heading, Skeleton, Text } from "@radix-ui/themes";
import { useLayoutEffect } from "react";
import { CircleAlert, RefreshCw, ServerOff } from "lucide-react";
import { Report, SUPPORTED_SCHEMA_VERSION } from "../api";
import { Automation } from "../pages/Automation";
import { Cluster } from "../pages/Cluster";
import { Explore } from "../pages/Explore";
import { Overview } from "../pages/Overview";
import { Backups } from "../pages/Backups";
import { Notifications } from "../pages/Notifications";
import { People } from "../pages/People";
import { Settings } from "../pages/Settings";
import { Workloads } from "../pages/Workloads";
import { Home } from "../pages/Home";
import { History } from "../pages/History";
import { AppLocation } from "./routes";
import { useMe } from "../lib/session";
import { setViewIdentity, setViewMode, useViewMode } from "../lib/preferences";
import { landingPath } from "./routes";

interface RouteContentProps {
  report: Report | null;
  error: string | null;
  clusterOnly: boolean;
  location: AppLocation;
  refresh: () => void;
}

// RouteContent picks what fills the shell: the pages that do not need a host report
// first, then the report-backed pages, then the loading and failure states.
export function RouteContent({ report, error, clusterOnly, location, refresh }: RouteContentProps) {
  const { me, loading: meLoading } = useMe();
  useLayoutEffect(() => setViewIdentity(me?.role, me?.viaToken ?? false, me && !me.viaToken ? me.viewMode ?? null : undefined), [me?.role, me?.viaToken, me?.viewMode]);
  const mode = useViewMode();
  const landing = landingPath(location.hasExplicitHash, mode);
  if (!location.hasExplicitHash && meLoading) return <Loading />;
  const path = landing ?? location.path;
  const basicPaths = ["home", "workloads", "backups", "notifications", "people"];
  const canSeeHistory = Boolean(me?.viaToken || me?.role === "admin" || me?.role === "owner");
  const hiddenInBasic = mode === "basic" && !basicPaths.includes(location.path) && !(location.path === "history" && canSeeHistory);
  return (
    <>
      {hiddenInBasic && (
        <p className="basic-hidden-hint">
          This page is hidden in the Basic menu.{" "}
          <Button variant="ghost" size="1" onClick={() => setViewMode("advanced")}>Show the full menu</Button>
        </p>
      )}
      <RouteOutcome path={path} report={report} error={error} clusterOnly={clusterOnly} location={location} refresh={refresh} />
    </>
  );
}

function RouteOutcome({ path, report, error, clusterOnly, location, refresh }: RouteContentProps & { path: string }) {
  if (path === "home") return report ? <Home report={report} /> : error ? <Unreachable error={error} onRetry={refresh} /> : <Loading />;
  switch (path) {
    case "cluster":
      // The cluster view comes from the cluster agent, which has no host report, so
      // it must not wait for one. A host report, when there is one, adds "This server".
      return <Cluster key={location.path} report={report} location={location} />;
    case "explore":
      return <Explore key={location.path} />;
    case "backups":
      // Backups are read from the cluster agent, so like the cluster view they do not wait for a host report.
      return <Backups key={location.path} />;
    case "people":
      return <People key={location.path} />;
    case "history":
      return <History key={location.path} />;
    case "notifications":
      return <Notifications key={location.path} />;
    case "settings":
      // Settings are the agent's own (assistant, security), so like the cluster view they
      // must not wait for a host report.
      return <Settings key={location.path} location={location} />;
  }
  if (report) return <Page report={report} location={location} refresh={refresh} />;
  if (clusterOnly) return <ClusterAgentOnly />;
  if (error) return <Unreachable error={error} onRetry={refresh} />;
  return <Loading />;
}

function Page({ report, location, refresh }: { report: Report; location: AppLocation; refresh: () => void }) {
  if (report.schemaVersion !== SUPPORTED_SCHEMA_VERSION) {
    return (
      <Callout.Root color="red" role="alert">
        <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
        <Callout.Text>
          The agent reports schema version {report.schemaVersion}, but this UI supports {SUPPORTED_SCHEMA_VERSION}. Update the UI or the agent so they match.
        </Callout.Text>
      </Callout.Root>
    );
  }

  // Keying on the full location resets a page's filters when a link such as
  // "unhealthy pods" navigates within the same route with different parameters.
  const key = `${location.path}?${location.params}`;
  switch (location.path) {
    case "workloads":
      // Not keyed on the address: moving between an app's tabs must not reset the list's filters.
      return <Workloads key="workloads" report={report} location={location} refresh={refresh} />;
    case "cluster":
      return <Cluster key={key} report={report} location={location} />;
    case "automation":
      return <Automation key={key} location={location} />;
    default:
      return <Overview key={key} report={report} />;
  }
}

// The cluster agent serves this same interface but has no host report of its own:
// host details live on each host's own agent. Say so, and point at the page that
// does work here.
function ClusterAgentOnly() {
  return (
    <Card size="4" style={{ maxWidth: 560, margin: "10vh auto 0" }}>
      <Flex direction="column" gap="3" py="2">
        <Heading size="5" as="h1">This is the cluster agent</Heading>
        <Text color="gray">
          It collects reports from every server's own agent, so it has no details of a single server. Open a server's own agent for
          those.
        </Text>
        <div>
          <Button asChild>
            <a href="#/cluster">Go to the cluster</a>
          </Button>
        </div>
      </Flex>
    </Card>
  );
}

function Loading() {
  return (
    <Flex direction="column" gap="4" aria-busy="true" aria-label="Loading">
      <Skeleton height="32px" width="200px" />
      <Skeleton height="96px" />
      <div className="tile-grid">
        {Array.from({ length: 6 }, (_, index) => (
          <Skeleton key={index} height="110px" />
        ))}
      </div>
    </Flex>
  );
}

function Unreachable({ error, onRetry }: { error: string; onRetry: () => void }) {
  return (
    <Card size="4" style={{ maxWidth: 560, margin: "10vh auto 0" }}>
      <Flex direction="column" align="center" gap="3" py="4">
        <ServerOff size={32} color="var(--red-11)" aria-hidden />
        <Heading size="5" as="h1">Can't reach the agent</Heading>
        <Text color="gray" align="center">
          {error}. Check that the agent is running, for example <Code>adaetum-agent serve</Code>, then try again.
        </Text>
        <Button onClick={onRetry}>
          <RefreshCw size={14} /> Try again
        </Button>
      </Flex>
    </Card>
  );
}
