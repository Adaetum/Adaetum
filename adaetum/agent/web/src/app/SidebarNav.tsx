import { Bell, Compass, DatabaseBackup, House, LayoutDashboard, LayoutGrid, Network, Settings, UserRound, Workflow, History as HistoryIcon } from "lucide-react";
import { ReactNode } from "react";
import { AppLocation, hrefFor, ROUTES, RouteId } from "./routes";
import { useAdvancedUser } from "../lib/preferences";
import { useMe } from "../lib/session";

const ICONS: Record<RouteId, ReactNode> = {
  home: <House size={18} />,
  overview: <LayoutDashboard size={18} />,
  workloads: <LayoutGrid size={18} />,
  automation: <Workflow size={18} />,
  cluster: <Network size={18} />,
  backups: <DatabaseBackup size={18} />,
  explore: <Compass size={18} />,
  people: <UserRound size={18} />,
  history: <HistoryIcon size={18} />,
  notifications: <Bell size={18} />,
  settings: <Settings size={18} />,
};

export function SidebarNav({ location, collapsed }: { location: AppLocation; collapsed: boolean }) {
  const advanced = useAdvancedUser();
  const { me } = useMe();
  const basicPaths: RouteId[] = ["home", "workloads", "backups", "notifications", "people", "history"];
  const canSeeHistory = Boolean(me?.viaToken || me?.role === "admin" || me?.role === "owner");
  const routes = ROUTES.filter((route) => (route.id !== "history" || canSeeHistory) && (advanced || basicPaths.includes(route.id)));
  return (
    <nav aria-label="Primary" className="nav">
      {routes.map((route) => {
        const settingsTab = location.path === "settings" ? location.params.get("tab") : null;
        const currentSettingsDestination = settingsTab === "people"
          ? "people"
          : settingsTab === "notifications"
            ? "notifications"
            : "settings";
        const isCurrent = location.path === route.id
          || (location.path === "settings" && currentSettingsDestination === route.id);
        return (
        <a
          key={route.id}
          href={hrefFor({ path: route.id })}
          className="nav-link"
          aria-current={isCurrent ? "page" : undefined}
          // With the labels hidden, the name is still what the link announces and shows on hover.
          title={collapsed ? route.label : undefined}
          aria-label={collapsed ? route.label : undefined}
        >
          {ICONS[route.id]}
          <span className="label">{route.label}</span>
        </a>
        );
      })}
      {!advanced && (me?.role === "admin" || me?.role === "owner") && (
        <details className="basic-advanced-links">
          <summary>More</summary>
          <a className="nav-link" href={hrefFor({ path: "automation" })}>Automation</a>
          <a className="nav-link" href="#/settings?tab=security">Security</a>
        </details>
      )}
    </nav>
  );
}
