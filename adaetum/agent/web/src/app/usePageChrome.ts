import { useEffect, useRef } from "react";
import { Report } from "../api";
import { summarizeAttention } from "../lib/attention";

// usePageChrome keeps the browser's own chrome in step with the app: scroll and focus
// follow the page, and the tab title carries the issue count.
export function usePageChrome(path: string, report: Report | null) {
  const previousPath = useRef(path);

  // A new page should start at the top, not at the previous page's scroll offset.
  useEffect(() => {
    window.scrollTo(0, 0);
    // Hash routing does not perform a document navigation, so move keyboard focus
    // to the main landmark when the operator chooses a different page.
    if (previousPath.current !== path) {
      document.getElementById("main")?.focus();
      previousPath.current = path;
    }
  }, [path]);

  // Surface the issue count in the tab title so a pinned tab works as a badge.
  useEffect(() => {
    const issues = report ? summarizeAttention(report).length : 0;
    document.title = issues > 0 ? `(${issues}) Adaetum` : "Adaetum";
  }, [report]);
}
