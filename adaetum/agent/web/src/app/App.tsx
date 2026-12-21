import { useEffect, useRef, useState } from "react";
import { useToken } from "../lib/auth";
import { AssistantProvider } from "../components/assistant/AssistantProvider";
import { Login } from "../pages/Login";
import { RouteContent } from "./AppContent";
import { ROUTES, useLocation } from "./routes";
import { Shell } from "./Shell";
import { useReport } from "./useReport";
import { summarizeAttention } from "../lib/attention";

const REFRESH_INTERVAL_MS = 30_000;

export function App() {
  const { report, error, refreshing, updatedAt, authRequired, refresh } = useReport(REFRESH_INTERVAL_MS);
  const token = useToken();
  // The cluster agent serves this interface but has no host report (404).
  const clusterOnly = error?.includes("HTTP 404") ?? false;
  const location = useLocation();
  const previousPath = useRef(location.path);
  const [announcement, setAnnouncement] = useState("");
  useEffect(() => {
    const page = ROUTES.find((route) => route.id === location.path)?.label ?? "Adaetum";
    if (previousPath.current === location.path) return;
    previousPath.current = location.path;
    window.scrollTo(0, 0);
    if (document.querySelector('[role="dialog"][data-state="open"], [data-radix-dialog-content][data-state="open"]')) return;
    document.getElementById("main")?.focus();
    setAnnouncement(page);
  }, [location.path]);
  useEffect(() => {
    const page = ROUTES.find((route) => route.id === location.path)?.label ?? "Adaetum";
    const issues = report ? summarizeAttention(report).length : 0;
    document.title = `${issues > 0 ? `(${issues}) ` : ""}${page} - Adaetum`;
  }, [location.path, report]);

  // Signed out: only the sign-in screen. No sidebar, pages or status, so nothing about the
  // server shows before someone proves who they are (see Login). The agent answers 401 to
  // the report request to say so, which is why every agent, host or cluster, must guard it.
  if (authRequired) {
    return (
      <main className="lock-screen" id="main">
        <Login rejected={token !== ""} onSignedIn={refresh} />
      </main>
    );
  }

  return (
    <AssistantProvider>
      <>
        <Shell
          report={report}
          error={error}
          refreshing={refreshing}
          updatedAt={updatedAt}
          refresh={refresh}
          location={location}
          intervalMs={REFRESH_INTERVAL_MS}
          clusterOnly={clusterOnly}
        >
          <RouteContent report={report} error={error} clusterOnly={clusterOnly} location={location} refresh={refresh} />
        </Shell>
        <div className="visually-hidden" aria-live="polite" aria-atomic="true">{announcement}</div>
      </>
    </AssistantProvider>
  );
}
