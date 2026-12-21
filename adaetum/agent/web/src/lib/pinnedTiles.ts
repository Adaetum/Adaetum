export type TileID = "health" | "backups" | "apps" | "metric";
export type MetricID = "disk" | "memory" | "workload-cpu";
export interface PinnedTile { id: TileID; metric?: MetricID }
export const DEFAULT_PINNED_TILES: PinnedTile[] = [{ id: "health" }, { id: "backups" }, { id: "apps" }];
export const MAX_PINNED_TILES = 12;
const tileIDs: TileID[] = ["health", "backups", "apps", "metric"];
const metricIDs: MetricID[] = ["disk", "memory", "workload-cpu"];

export function parsePinnedTiles(value: unknown): PinnedTile[] | null {
  if (!Array.isArray(value) || value.length > MAX_PINNED_TILES) return null;
  const result: PinnedTile[] = [];
  const seen = new Set<string>();
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) return null;
    const keys = Object.keys(item);
    if (!tileIDs.includes(item.id) || (item.id === "metric"
      ? keys.length !== 2 || !metricIDs.includes(item.metric)
      : keys.length !== 1)) return null;
    const key = item.id === "metric" ? `${item.id}:${item.metric}` : item.id;
    if (seen.has(key)) return null;
    seen.add(key);
    result.push(item.id === "metric" ? { id: "metric", metric: item.metric } : { id: item.id });
  }
  return result;
}

export function mergePinnedTiles(value: unknown): PinnedTile[] {
  if (!Array.isArray(value)) return DEFAULT_PINNED_TILES;
  const cleaned: PinnedTile[] = [];
  const seen = new Set<string>();
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item) || !tileIDs.includes(item.id)) continue;
    if (item.id === "metric") {
      if (metricIDs.includes(item.metric)) {
        const key = `${item.id}:${item.metric}`;
        if (!seen.has(key)) { cleaned.push({ id: "metric", metric: item.metric }); seen.add(key); }
      }
    } else if (Object.keys(item).length === 1 && !seen.has(item.id)) { cleaned.push({ id: item.id }); seen.add(item.id); }
    if (cleaned.length === MAX_PINNED_TILES) break;
  }
  return cleaned;
}
export function addPinnedTile(tiles: PinnedTile[], tile: PinnedTile): PinnedTile[] {
  return tiles.length >= MAX_PINNED_TILES ? tiles : [...tiles, tile];
}
export function removePinnedTile(tiles: PinnedTile[], index: number): PinnedTile[] {
  return tiles.filter((_, i) => i !== index);
}
export function movePinnedTile(tiles: PinnedTile[], index: number, direction: -1 | 1): PinnedTile[] {
  const next = [...tiles], target = index + direction;
  if (target < 0 || target >= next.length) return next;
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}
