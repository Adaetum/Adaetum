import { useToken } from "../lib/auth";
import { AssistantProvider } from "../components/assistant/AssistantProvider";
import { Login } from "../pages/Login";
import { RouteContent } from "./AppContent";
import { useLocation } from "./routes";
import { Shell } from "./Shell";
import { usePageChrome } from "./usePageChrome";
import { useReport } from "./useReport";

const REFRESH_INTERVAL_MS = 30_000;

export function App() {
  const { report, error, refreshing, updatedAt, authRequired, refresh } = useReport(REFRESH_INTERVAL_MS);
  const token = useToken();
  // The cluster agent serves this interface but has no host report (404).
  const clusterOnly = error?.includes("HTTP 404") ?? false;
  const location = useLocation();
  usePageChrome(location.path, report);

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
    </AssistantProvider>
  );
}
