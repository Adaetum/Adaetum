import { AttentionItem } from "./attention";

function localCheckedAt(value: Date | string | number | null): string {
  if (value === null) return "unknown";
  const date = value instanceof Date ? value : new Date(value);
  if (!Number.isFinite(date.getTime())) return "unknown";
  return `${date.toLocaleDateString()} ${date.toLocaleTimeString()}`;
}

function plainIssue(item: AttentionItem): string {
  // `detail` may contain operator-only instructions or backend text; only the
  // explicitly curated plain-language field is safe to forward.
  const detail = item.means?.trim();
  return detail ? `${item.title}: ${detail}` : item.title;
}

export function buildAdminMessage(
  items: AttentionItem[] | AttentionItem,
  options: { checkedAt: Date | string | number | null; pageUrl: string },
): string {
  const list = Array.isArray(items) ? items : [items];
  const affected = [...new Set(list.map((item) => item.affected?.trim()).filter((value): value is string => Boolean(value)))];
  const next = [...new Set(list.map((item) => item.next?.trim()).filter((value): value is string => Boolean(value)))];
  return [
    "Hi, something needs attention on our server.",
    "",
    ...list.map((item) => `- ${plainIssue(item)}`),
    "",
    `What may be affected: ${affected.length ? affected.join("; ") : "Please review the issue above."}`,
    ...(next.length ? [`What to do next: ${next.join("; ")}`] : []),
    `Checked: ${localCheckedAt(options.checkedAt)}`,
    `More details: ${options.pageUrl}`,
  ].join("\n");
}
