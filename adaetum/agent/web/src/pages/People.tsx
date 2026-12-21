import { Badge, Button, Callout, Card, Flex, Select, Skeleton, Text, TextField } from "@radix-ui/themes";
import { CircleAlert, Info, UserPlus } from "lucide-react";
import { FormEvent, useCallback, useEffect, useState } from "react";
import { PageHeader } from "../components/PageHeader";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { AuthRequiredError } from "../lib/auth";
import { AuthState, Person, addPerson, fetchAuthState, fetchPeople, removePerson, setPersonRole, signPersonOut, useMe } from "../lib/session";

// People: who can sign in. Everyone signed in can see the list; only an owner changes it,
// and only on the server that owns the accounts (the cluster). A host copies the list from
// the cluster, so it shows it read-only.
export function People() {
  const { me } = useMe();
  const [auth, setAuth] = useState<AuthState | null>(null);
  const [data, setData] = useState<{ mode: string; people: Person[] } | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    try {
      setData(await fetchPeople());
      setError("");
    } catch (failure) {
      setError(loadMessage(failure));
    }
  }, []);
  useEffect(() => {
    void fetchAuthState().then(setAuth);
    void load();
  }, [load]);

  const owner = Boolean(me && (me.viaToken || me.role === "owner"));
  const replica = data?.mode === "replica";
  const change = async (action: () => Promise<void>, done: string) => {
    setNotice("");
    try {
      await action();
      setNotice(done);
      setError("");
      await load();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
      throw failure;
    }
  };

  return (
    <>
      <PageHeader title="People" description="Who can sign in to this server with their own account." />
      <Flex direction="column" gap="4">
        {auth && !auth.enabled && (
          <Callout.Root color="gray"><Callout.Icon><Info size={16} /></Callout.Icon><Callout.Text>This server has no accounts set up: it uses the access token only.</Callout.Text></Callout.Root>
        )}
        {error && <Callout.Root color="red" role="alert"><Callout.Icon><CircleAlert size={16} /></Callout.Icon><Callout.Text>{error}</Callout.Text></Callout.Root>}
        {notice && <Callout.Root color="green" role="status" size="1"><Callout.Text>{notice}</Callout.Text></Callout.Root>}
        {replica && (
          <Callout.Root color="gray"><Callout.Icon><Info size={16} /></Callout.Icon>
            <Callout.Text>This server copies its accounts from the cluster, so people are added, changed and removed there. A change reaches this server within a few seconds while the cluster is up.</Callout.Text>
          </Callout.Root>
        )}

        {!data && !error && <Skeleton height="160px" aria-busy="true" aria-label="Loading people" />}
        {data && <PeopleTable people={data.people} meId={me?.id} editable={owner && !replica} change={change} />}

        {owner && data && !replica && <AddPerson onAdd={(person) => change(() => addPerson(person), `${person.name} can now sign in.`)} />}
      </Flex>
    </>
  );
}

function loadMessage(failure: unknown): string {
  if (failure instanceof AuthRequiredError) return "Sign in to see who has an account.";
  return failure instanceof Error ? failure.message : String(failure);
}

// "owner" and "admin" take an article of their own; the rest follow the usual a/an rule.
function roleSentence(role: string): string {
  if (role === "admin") return "an admin";
  return `a${role === "owner" ? "n" : ""} ${role}`;
}

type Change = (action: () => Promise<void>, done: string) => Promise<void>;

function PeopleTable({ people, meId, editable, change }: { people: Person[]; meId?: string; editable: boolean; change: Change }) {
  return (
    <Card size="2">
      <div className="advanced-scroll">
        <table className="sizing-table">
          <thead><tr><th>Name</th><th>Email</th><th>Role</th>{editable && <th aria-label="Actions" />}</tr></thead>
          <tbody>
            {people.map((person) => <PersonRow key={person.id} person={person} isMe={meId === person.id} editable={editable} change={change} />)}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function PersonRow({ person, isMe, editable, change }: { person: Person; isMe: boolean; editable: boolean; change: Change }) {
  const [open, setOpen] = useState<"role" | "signout" | null>(null);
  // The role a person has chosen in the dropdown but not yet confirmed. The dropdown itself
  // always shows the saved role, so cancelling or failing leaves it unchanged.
  const [pendingRole, setPendingRole] = useState<string | null>(null);
  const [actionBusy, setActionBusy] = useState(false);
  const currentRole = person.role;
  const nextRole = pendingRole ?? currentRole;
  const roleText = (role: string) => role === "owner" ? "manage people and all settings" : role === "admin" ? "change settings but not manage people" : "look only, without changing settings";
  const roleDescription = `${person.name}'s role will change from ${currentRole} to ${nextRole}. A ${nextRole} can ${roleText(nextRole)}.`;
  const runChange = async (action: () => Promise<void>, done: string) => {
    setActionBusy(true);
    try { await change(action, done); } finally { setActionBusy(false); }
  };
  return (
    <tr>
      <td>{person.name}{isMe && <> <Badge variant="outline" color="gray">you</Badge></>}</td>
      <td>{person.email}</td>
      <td>
        {editable ? (
          <Select.Root size="1" value={person.role} onValueChange={(role) => { setPendingRole(role); setOpen("role"); }}>
            <Select.Trigger aria-label={`Role for ${person.name}`} />
            <Select.Content>
              <Select.Item value="owner">owner</Select.Item>
              <Select.Item value="admin">admin</Select.Item>
              <Select.Item value="member">member</Select.Item>
            </Select.Content>
          </Select.Root>
        ) : person.role}
      </td>
      {editable && (
        <td>
          <Flex gap="2" justify="end">
            <Button size="1" variant="ghost" color="gray" onClick={() => setOpen("signout")}>Sign out everywhere</Button>
            <Remove person={person} onConfirm={() => runChange(() => removePerson(person.id), `${person.name} was removed.`)} />
          </Flex>
        </td>
      )}
      <ConfirmDialog open={open === "role"} onOpenChange={(value) => setOpen(value ? "role" : null)} title={`Change ${person.name}'s role?`} description={roleDescription} confirmLabel="Change role" busy={actionBusy} onConfirm={async () => {
        await runChange(() => setPersonRole(person.id, nextRole), `${person.name} is now ${roleSentence(nextRole)}.`);
      }} />
      <ConfirmDialog open={open === "signout"} onOpenChange={(value) => setOpen(value ? "signout" : null)} title={`Sign ${person.name} out everywhere?`} description={`${person.name} will be signed out of every device and will have to sign in again.`} confirmLabel="Sign out everywhere" busy={actionBusy} onConfirm={() => runChange(() => signPersonOut(person.id), `${person.name} was signed out everywhere.`)} />
    </tr>
  );
}

function Remove({ person, onConfirm }: { person: Person; onConfirm: () => Promise<void> }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button size="1" variant="ghost" color="red" onClick={() => setOpen(true)}>Remove</Button>
      <ConfirmDialog open={open} onOpenChange={setOpen} tone="danger" title={`Remove ${person.name}?`} description={`They will no longer be able to sign in, and will be signed out everywhere. This reaches every server within a few seconds. If a server is offline when you remove someone, it keeps accepting their sign-in until it reconnects.`} confirmLabel="Remove" onConfirm={onConfirm} />
    </>
  );
}

// A password the owner can hand over; the new person should change it.
function generate(): string {
  const letters = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  return Array.from(crypto.getRandomValues(new Uint8Array(20)), (n) => letters[n % letters.length]).join("");
}

function AddPerson({ onAdd }: { onAdd: (person: { name: string; email: string; password: string; role: string }) => Promise<void> }) {
  const [form, setForm] = useState({ name: "", email: "", password: "", role: "member" });
  const set = (key: "name" | "email" | "password") => (event: { target: { value: string } }) => setForm({ ...form, [key]: event.target.value });
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    await onAdd(form);
    setForm({ name: "", email: "", password: "", role: "member" });
  };
  return (
    <Card size="3">
      <form onSubmit={submit}>
        <Flex direction="column" gap="3">
          <Flex gap="2" align="center"><UserPlus size={16} aria-hidden /><Text size="3" weight="medium">Add a person</Text></Flex>
          <Flex gap="3" wrap="wrap">
            <TextField.Root style={{ flex: 1, minWidth: 160 }} placeholder="Name" aria-label="Name" value={form.name} onChange={set("name")} />
            <TextField.Root style={{ flex: 1, minWidth: 200 }} type="email" placeholder="Email" aria-label="Email" value={form.email} onChange={set("email")} />
            <Select.Root value={form.role} onValueChange={(role) => setForm({ ...form, role })}>
              <Select.Trigger aria-label="Role" />
              <Select.Content>
                <Select.Item value="member">member (look only)</Select.Item>
                <Select.Item value="admin">admin (can change things)</Select.Item>
                <Select.Item value="owner">owner (also manages people)</Select.Item>
              </Select.Content>
            </Select.Root>
          </Flex>
          <Flex gap="3" wrap="wrap" align="center">
            <TextField.Root style={{ flex: 1, minWidth: 220 }} placeholder="A starting password (12 or more characters)" aria-label="Starting password" value={form.password} onChange={set("password")} autoComplete="off" />
            <Button type="button" variant="soft" color="gray" onClick={() => setForm({ ...form, password: generate() })}>Make one</Button>
            <Button type="submit" disabled={!form.name.trim() || !form.email.trim() || form.password.length < 12}>Add</Button>
          </Flex>
          <Text size="1" color="gray">Give them the password in person or over a private channel, and ask them to change it after signing in. It isn't shown again.</Text>
        </Flex>
      </form>
    </Card>
  );
}
