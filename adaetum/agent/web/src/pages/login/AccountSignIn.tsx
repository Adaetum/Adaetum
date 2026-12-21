import { Button, Flex, Text, TextField } from "@radix-ui/themes";
import { FormEvent, useId, useState } from "react";
import { signInWithAccount } from "../../lib/session";
import { Problem } from "./Problem";

const PROBLEMS = {
  wrong: "That email and password didn't match.",
  "slow-down": "Too many tries. Wait a moment and try again.",
  unavailable: "The account sign-in service isn't answering. Try the emergency sign-in code instead.",
} as const;

export function AccountSignIn({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);
  const [copyStatus, setCopyStatus] = useState("");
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

  const copyRequest = async () => {
    const request = `Hi, I can't sign in to ${window.location.origin}. Can you reset my password? My email is${email ? ` ${email}` : "\n"}`;
    try {
      await navigator.clipboard.writeText(request);
      setCopyStatus("Request copied.");
    } catch {
      setCopyStatus("Could not copy the request. Please copy it another way.");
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
      <Flex direction="column" gap="2" mt="3">
        <Text size="2" color="gray">
          Forgot your password? Ask an owner of this server to reset it. If there is no owner you can ask, use the{" "}
          <a href="https://github.com/Adaetum/Adaetum/blob/main/adaetum/agent/docs/recovery-login.md#if-the-only-owner-is-locked-out">locked-out recovery steps</a>.
        </Text>
        <Button type="button" variant="soft" color="gray" size="2" onClick={() => void copyRequest()}>Copy a request</Button>
        <Text size="2" color="gray" role="status" aria-live="polite">{copyStatus}</Text>
      </Flex>
    </form>
  );
}
