import { Button, Callout, Flex, Link } from "@radix-ui/themes";
import { Info } from "lucide-react";
import { useState } from "react";
import { hrefFor } from "../app/routes";
import { useTailnetHttps } from "../lib/tailnetApi";

const DISMISSED = "adaetum.tailnetHttpsNotice.dismissed";
function wasDismissed(): boolean {
  try { return window.localStorage.getItem(DISMISSED) === "1"; } catch { return false; }
}

// Suggests turning on Tailscale HTTPS. Off is a working setup, so this is a note that can be
// put away for good, and never one of the "Things to look at".
export function TailnetHttpsNotice() {
  const { value } = useTailnetHttps(60_000);
  const [dismissed, setDismissed] = useState(wasDismissed);
  if (dismissed || value?.state !== "off") return null;
  const dismiss = () => {
    try { window.localStorage.setItem(DISMISSED, "1"); } catch { /* hidden until the page is reloaded */ }
    setDismissed(true);
  };
  return (
    <Callout.Root color="blue">
      <Callout.Icon><Info size={16} /></Callout.Icon>
      <Callout.Text>
        Tailscale HTTPS is off, so your private links open with http:// and signing in to Rancher or Gitea through them does not work.
      </Callout.Text>
      <Flex gap="4" align="center">
        <Link size="2" href={hrefFor({ path: "settings", params: { tab: "tailnet" } })}>Turn it on</Link>
        <Button size="1" variant="ghost" onClick={dismiss}>Leave it off</Button>
      </Flex>
    </Callout.Root>
  );
}
