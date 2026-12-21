import { Compass, DatabaseBackup, LayoutDashboard, LayoutGrid, Network, Settings, Workflow } from "lucide-react";
import { ReactNode } from "react";
import { AppLocation, hrefFor, ROUTES, RouteId } from "./routes";

const ICONS: Record<RouteId, ReactNode> = {
  overview: <LayoutDashboard size={18} />,
  workloads: <LayoutGrid size={18} />,
  automation: <Workflow size={18} />,
  cluster: <Network size={18} />,
  backups: <DatabaseBackup size={18} />,
  explore: <Compass size={18} />,
  settings: <Settings size={18} />,
};

export function SidebarNav({ location, collapsed }: { location: AppLocation; collapsed: boolean }) {
  return (
    <nav aria-label="Primary" className="nav">
      {ROUTES.map((route) => (
        <a
          key={route.id}
          href={hrefFor({ path: route.id })}
          className="nav-link"
          aria-current={location.path === route.id ? "page" : undefined}
          // With the labels hidden, the name is still what the link announces and shows on hover.
          title={collapsed ? route.label : undefined}
          aria-label={collapsed ? route.label : undefined}
        >
          {ICONS[route.id]}
          <span className="label">{route.label}</span>
        </a>
      ))}
    </nav>
  );
}
