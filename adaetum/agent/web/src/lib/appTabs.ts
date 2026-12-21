import { hrefFor } from "../app/routes";
import { AppCard, cardKey } from "./apps";

export const APP_TABS = [
  { id: "overview", label: "Overview" },
  { id: "resources", label: "Sizing" },
  { id: "storage", label: "Storage" },
  { id: "trace", label: "How it fits" },
  { id: "deployments", label: "Deployments" },
  { id: "details", label: "Details" },
] as const;
export type AppTab = (typeof APP_TABS)[number]["id"];

export const appHref = (card: AppCard, tab?: AppTab) => hrefFor({ path: "workloads", params: tab && tab !== "overview" ? { app: cardKey(card), tab } : { app: cardKey(card) } });
