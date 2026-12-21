import { authedFetch } from "./auth";
import type { ViewMode } from "./viewMode";

export type ViewModeSaveResult = "saved" | "browser-only" | "failed";

export async function saveViewMode(mode: ViewMode | null): Promise<ViewModeSaveResult> {
  try {
    const response = await authedFetch("/api/v1/me/preferences", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ viewMode: mode }),
    });
    if (response.ok) return "saved";
    if (response.status === 409) return "browser-only";
    return "failed";
  } catch {
    return "failed";
  }
}
