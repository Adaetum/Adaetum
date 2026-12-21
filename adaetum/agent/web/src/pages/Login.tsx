import { Button, Card, Flex, Heading } from "@radix-ui/themes";
import { KeyRound } from "lucide-react";
import { useEffect, useState } from "react";
import { AuthState, fetchAuthState } from "../lib/session";
import { AccountSignIn } from "./login/AccountSignIn";
import { FirstOwner } from "./login/FirstOwner";
import { LoginNotices } from "./login/LoginNotices";
import { loginView } from "./login/loginView";
import { TokenSignIn } from "./login/TokenSignIn";

interface LoginProps {
  // True when a token was already tried and the agent turned it down.
  rejected: boolean;
  // May return a promise; the token form waits for it so it can tell "still checking"
  // apart from "turned down".
  onSignedIn: () => void | Promise<void>;
}

// Login is the one screen before anything else. It asks the agent what it offers:
//   - accounts, with the first-run setup if nobody has one yet (a code shown on the server);
//   - the access token, always: the emergency way in, and the only way when this agent has
//     no accounts or its sign-in service is down.
// The page itself holds no server data, so showing it before sign-in leaks nothing. The token
// stays in this tab (see lib/auth.ts); an account sign-in is a cookie the agent sets.
export function Login({ rejected, onSignedIn }: LoginProps) {
  const [state, setState] = useState<AuthState | null>(null);
  const [useToken, setUseToken] = useState(false);

  useEffect(() => {
    void fetchAuthState().then(setState);
  }, []);

  const view = loginView(state, useToken);

  return (
    <Card size="4" style={{ maxWidth: 480, margin: "10vh auto 0" }}>
      <Flex direction="column" gap="4" py="2">
        <Flex align="center" gap="2">
          <KeyRound size={20} aria-hidden />
          <Heading size="5" as="h1">{state?.needsSetup ? "Set up this server" : "Sign in"}</Heading>
        </Flex>

        <LoginNotices state={state} />

        {view.firstOwner && <FirstOwner onDone={onSignedIn} />}
        {view.accountSignIn && <AccountSignIn onDone={onSignedIn} />}
        {view.token && <TokenSignIn rejected={rejected} onSignedIn={onSignedIn} />}

        {view.toggle && (
          <Button type="button" variant="ghost" color="gray" size="1" onClick={() => setUseToken((value) => !value)}>
            {useToken ? "Sign in with an account instead" : "Use the emergency sign-in code instead"}
          </Button>
        )}

        <details>
          <summary style={{ cursor: "pointer", color: "var(--gray-11)", fontSize: "var(--font-size-1)" }}>Locked out?</summary>
          <p style={{ color: "var(--gray-11)", fontSize: "var(--font-size-2)", marginBottom: 0 }}>
            Use the cluster emergency token to sign in, create or restore an owner, then replace the token.{" "}
            <a href="https://github.com/Adaetum/Adaetum/blob/main/adaetum/agent/docs/recovery-login.md#if-the-only-owner-is-locked-out">Read the recovery steps</a>.
          </p>
        </details>
      </Flex>
    </Card>
  );
}
