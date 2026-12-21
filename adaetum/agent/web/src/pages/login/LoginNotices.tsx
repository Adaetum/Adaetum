import { Callout } from "@radix-ui/themes";
import { Info } from "lucide-react";
import type { AuthState } from "../../lib/session";

function Notice({ children }: { children: string }) {
  return (
    <Callout.Root color="amber" size="1" role="status">
      <Callout.Icon><Info size={14} /></Callout.Icon>
      <Callout.Text>{children}</Callout.Text>
    </Callout.Root>
  );
}

// Why account sign-in is missing or limited, when the agent says so.
export function LoginNotices({ state }: { state: AuthState | null }) {
  if (!state?.enabled) return null;
  return (
    <>
      {state.unavailable && <Notice>Signing in with an account isn't working right now. The access token still does.</Notice>}
      {state.mode === "replica" && !state.hasAccounts && (
        <Notice>This server has not received the accounts from the cluster yet. Use the access token for now.</Notice>
      )}
    </>
  );
}
