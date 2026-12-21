import { authedFetch } from "./auth";
import { PinnedTile } from "./pinnedTiles";
export type PinnedTilesSaveResult = "saved" | "browser-only" | "failed";
export async function savePinnedTiles(pinnedTiles: PinnedTile[]): Promise<PinnedTilesSaveResult> {
  try {
    const response = await authedFetch("/api/v1/me/preferences", {
      method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ pinnedTiles }),
    });
    if (response.ok) return "saved";
    return response.status === 409 ? "browser-only" : "failed";
  } catch { return "failed"; }
}
