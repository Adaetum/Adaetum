import { Button, Code, Flex, Text, TextField } from "@radix-ui/themes";
import { FormEvent, useId, useState } from "react";
import { PasswordRules } from "../../components/PasswordRules";
import { passwordAcceptable } from "../../lib/password";
import { setUpFirstOwner, signInWithAccount } from "../../lib/session";
import { Problem } from "./Problem";

interface OwnerForm {
  code: string;
  name: string;
  email: string;
  password: string;
}

const canSubmit = (form: OwnerForm, busy: boolean) =>
  !busy && Boolean(form.code.trim() && form.name.trim() && form.email.trim()) && passwordAcceptable(form.password);

// The first person to set up a fresh server must prove they are at it: the code is printed
// on the server's console and kept in a file only the server's administrator can read.
export function FirstOwner({ onDone }: { onDone: () => void }) {
  const [form, setForm] = useState<OwnerForm>({ code: "", name: "", email: "", password: "" });
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);
  const codeId = useId();
  const nameId = useId();
  const emailId = useId();
  const passwordId = useId();
  const rulesId = useId();
  const set = (key: keyof OwnerForm) => (event: { target: { value: string } }) => setForm({ ...form, [key]: event.target.value });

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    const failure = await setUpFirstOwner(form);
    if (failure) {
      setBusy(false);
      setProblem(failure);
      return;
    }
    const signedIn = await signInWithAccount(form.email, form.password);
    setBusy(false);
    if (signedIn === "ok") onDone();
    else setProblem("Your account was made, but signing in failed. Try signing in again.");
  };

  return (
    <form onSubmit={submit}>
      <Flex direction="column" gap="3">
        <Text size="2" color="gray">
          Nobody has an account on this server yet. Make the first one, which will be its owner. Enter your recovery password (the one you chose
          in setup) as the setup code. If this server was not set up with one, use the code shown on the
          server: look in its log, or run <Code variant="ghost">sudo cat /var/lib/adaetum/auth/setup-code</Code>.
        </Text>
        {problem && <Problem>{problem}</Problem>}
        <label htmlFor={codeId}>
          <Text as="div" size="2" weight="medium" mb="1">Setup code</Text>
          <TextField.Root id={codeId} autoFocus autoComplete="off" spellCheck={false} placeholder="Recovery password or ABCD-EFGH-JKLM" value={form.code} onChange={set("code")} />
        </label>
        <label htmlFor={nameId}>
          <Text as="div" size="2" weight="medium" mb="1">Your name</Text>
          <TextField.Root id={nameId} autoComplete="name" value={form.name} onChange={set("name")} />
        </label>
        <label htmlFor={emailId}>
          <Text as="div" size="2" weight="medium" mb="1">Email</Text>
          <TextField.Root id={emailId} type="email" autoComplete="username" value={form.email} onChange={set("email")} />
        </label>
        <label htmlFor={passwordId}>
          <Text as="div" size="2" weight="medium" mb="1">Password</Text>
          <TextField.Root id={passwordId} type="password" autoComplete="new-password" aria-describedby={rulesId} value={form.password} onChange={set("password")} />
          <div id={rulesId}><PasswordRules password={form.password} /></div>
        </label>
        <Button type="submit" disabled={!canSubmit(form, busy)}>
          {busy ? "Setting up…" : "Create the owner account"}
        </Button>
      </Flex>
    </form>
  );
}
