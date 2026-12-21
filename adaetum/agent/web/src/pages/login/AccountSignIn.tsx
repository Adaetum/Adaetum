import { Button, Flex, Text, TextField } from "@radix-ui/themes";
import { FormEvent, useId, useState } from "react";
import { signInWithAccount } from "../../lib/session";
import { Problem } from "./Problem";

const PROBLEMS = {
  wrong: "That email and password didn't match.",
  "slow-down": "Too many tries. Wait a moment and try again.",
  unavailable: "The sign-in service isn't answering. Try the access token instead.",
} as const;

export function AccountSignIn({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);
  const emailId = useId();
  const passwordId = useId();

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    const result = await signInWithAccount(email, password);
    setBusy(false);
    if (result === "ok") {
      setPassword("");
      onDone();
    } else {
      setProblem(PROBLEMS[result]);
    }
  };

  return (
    <form onSubmit={submit}>
      <Flex direction="column" gap="3">
        {problem && <Problem>{problem}</Problem>}
        <label htmlFor={emailId}>
          <Text as="div" size="2" weight="medium" mb="1">Email</Text>
          <TextField.Root id={emailId} type="email" autoComplete="username" autoFocus value={email} onChange={(event) => setEmail(event.target.value)} />
        </label>
        <label htmlFor={passwordId}>
          <Text as="div" size="2" weight="medium" mb="1">Password</Text>
          <TextField.Root id={passwordId} type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} />
        </label>
        <Button type="submit" disabled={busy || !email.trim() || !password}>{busy ? "Signing in…" : "Sign in"}</Button>
      </Flex>
    </form>
  );
}
