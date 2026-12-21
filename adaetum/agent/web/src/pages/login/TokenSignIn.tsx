import { Button, Code, Flex, Text, TextField } from "@radix-ui/themes";
import { FormEvent, useId, useState } from "react";
import { tokenStore } from "../../lib/auth";
import { Problem } from "./Problem";

export function TokenSignIn({ rejected, onSignedIn }: { rejected: boolean; onSignedIn: () => void | Promise<void> }) {
  const [value, setValue] = useState("");
  // `rejected` only means "a token is stored and this screen is still up". While the
  // agent is still answering the token just entered that is not a rejection, so the
  // warning waits until the check has finished.
  const [checking, setChecking] = useState(false);
  const tokenId = useId();

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const token = value.trim();
    if (!token || checking) return;
    tokenStore.set(token);
    setValue("");
    setChecking(true);
    try {
      await onSignedIn();
    } finally {
      setChecking(false);
    }
  };

  return (
    <form onSubmit={submit}>
      <Flex direction="column" gap="3">
        <Text color="gray" size="2">
          This emergency sign-in code works here even when nothing else does. On a server set up with a recovery password, that
          password is the code. Otherwise you can read it on the server with{" "}
          <Code variant="ghost">sudo cat /etc/adaetum/agent-token</Code>.
        </Text>
        <Text size="1" color="gray">Operators may know this as an access token.</Text>
        <Text size="2" color="gray">
          No owner to ask? Use the{" "}
          <a href="https://github.com/Adaetum/Adaetum/blob/main/adaetum/agent/docs/recovery-login.md#if-the-only-owner-is-locked-out">locked-out recovery steps</a>{" "}
          to regain access and create an owner.
        </Text>
        {checking && <Text color="gray" size="2">Checking the token…</Text>}
        {rejected && !checking && <Problem>That token wasn't accepted. Check it and try again.</Problem>}
        <label htmlFor={tokenId}>
          <Text as="div" size="2" weight="medium" mb="1">Emergency sign-in code</Text>
          <TextField.Root id={tokenId} type="password" autoComplete="off" spellCheck={false} value={value} onChange={(event) => setValue(event.target.value)} placeholder="Paste the token" />
        </label>
        <Button type="submit" disabled={!value.trim() || checking}>Sign in with the code</Button>
      </Flex>
    </form>
  );
}
