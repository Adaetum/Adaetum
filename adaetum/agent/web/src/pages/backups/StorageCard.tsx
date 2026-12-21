import { AlertDialog, Button, Callout, Card, Code, Flex, Select, Text, TextField } from "@radix-ui/themes";
import { StatusBadge } from "../../components/StatusBadge";
import { CloudflareAccount, StorageInfo, StorageRequest, StorageResult } from "../../lib/backupsApi";
import { Problem } from "./Problem";
import { useStorageRemoval, useStorageSetup } from "./useStorage";

type Tier = "scheduled" | "sync";

const PROVIDER_LABEL: Record<string, string> = { r2: "Cloudflare R2", s3: "S3-compatible", azure: "Azure Blob Storage" };

interface FieldSpec {
  label: string;
  key: keyof StorageRequest;
  secret?: boolean;
  hint?: string;
  placeholder?: string;
}

// The inputs each provider needs, in order.
const PROVIDER_FIELDS: Record<string, FieldSpec[]> = {
  r2: [{ label: "Cloudflare API token", key: "token", secret: true, hint: "Needs Account API Tokens Write and Workers R2 Storage Write on the account. It is used once to make a bucket and a key that reaches only that bucket, and is not kept." }],
  s3: [
    { label: "Bucket", key: "bucket", hint: "It must already exist." },
    { label: "Endpoint", key: "endpoint", placeholder: "https://storage.googleapis.com", hint: "Leave empty for AWS S3. For Google Cloud Storage use https://storage.googleapis.com with its interoperability (HMAC) keys." },
    { label: "Region", key: "region", placeholder: "us-east-1", hint: "Required for AWS S3. Use auto when the service has none." },
    { label: "Access key id", key: "accessKeyId", secret: true },
    { label: "Secret access key", key: "secretAccessKey", secret: true },
  ],
  azure: [
    { label: "Storage account name", key: "account" },
    { label: "Container", key: "container", hint: "It must already exist." },
    { label: "Account key", key: "accountKey", secret: true },
  ],
};

// Where copies are kept. The two types are set up separately, so one can use Cloudflare R2 and
// the other AWS, Google or Azure. Credentials go to OpenBao and are not shown again; to change
// them, remove the secret in OpenBao and choose again.
export function StorageCard({ tier, info, scheduledInfo, onDone }: { tier: Tier; info?: StorageInfo; scheduledInfo?: StorageInfo; onDone: () => void }) {
  const setup = useStorageSetup(tier, onDone);
  const removal = useStorageRemoval(tier, onDone);
  if (info?.configured && !setup.done) return <ConfiguredStorage tier={tier} info={info} {...removal} />;
  if (setup.done) return <StorageReady tier={tier} done={setup.done} />;
  return (
    <Card size="3">
      <Flex direction="column" gap="2">
        <Flex gap="2" align="center"><Text size="3" weight="medium">Backup storage outside this server</Text><StatusBadge tone="gray">Not configured</StatusBadge></Flex>
        <Text size="2" color="gray">
          {tier === "scheduled" ? "Where scheduled copies are kept, outside this server." : "Where automatic copies are kept. This can be the same place as scheduled copies or somewhere else."}
        </Text>
        {!setup.open
          ? <Button onClick={() => setup.setOpen(true)} style={{ alignSelf: "start" }}>Choose storage</Button>
          : <StorageForm tier={tier} canReuse={tier === "sync" && Boolean(scheduledInfo?.configured)} {...setup} />}
      </Flex>
    </Card>
  );
}

function ConfiguredStorage({ tier, info, removing, removal, removeError, remove }: { tier: Tier; info: StorageInfo; removing: boolean; removal: ReturnType<typeof useStorageRemoval>["removal"]; removeError: string | null; remove: () => void }) {
  return (
    <Card size="3">
      <Flex direction="column" gap="1">
        <Flex gap="2" align="center"><Text size="3" weight="medium">Backup storage outside this server</Text><StatusBadge tone="green">Settings saved</StatusBadge></Flex>
        <Text size="2">{PROVIDER_LABEL[info.provider ?? ""] ?? info.provider}: <Code>{info.bucket}</Code></Text>
        <Text size="2">“Settings saved” means the storage details are configured. It does not mean a copy was made or that a copy can be restored.</Text>
        <Text size="2" weight="medium">Next steps</Text>
        <ul style={{ margin: 0, paddingLeft: "1.2rem" }}>
          <li><Text size="2">Settings saved.</Text></li>
          <li><Text size="2">Change approved: approval status is not available here.</Text></li>
          <li><Text size="2">First copy made: copy status is not available here.</Text></li>
        </ul>
        <Text size="1" color="gray">Access details are stored securely and are not shown. To change the storage, remove it here and choose again.</Text>
        <Flex gap="2" align="center" mt="1">
          <AlertDialog.Root>
            <AlertDialog.Trigger><Button size="1" variant="soft" color="red" loading={removing}>Remove this storage</Button></AlertDialog.Trigger>
            <AlertDialog.Content maxWidth="460px">
              <AlertDialog.Title>Remove {tier === "scheduled" ? "scheduled backup" : "automatic copy"} storage?</AlertDialog.Title>
              <AlertDialog.Description size="2">
                {tier === "scheduled"
                  ? "This proposes turning scheduled backups off. Approve the proposed change before it takes effect (pull request), then remove the storage again to forget the credentials. "
                  : "Access details, including the encryption password, are set aside. "}
                Nothing is deleted from the storage provider and copies in the bucket stay. The credentials are only set aside, so an operator can restore them
                {tier === "sync" ? ", which is the only way to read the copies already made" : ""}. Removal is blocked while stored data still uses this storage.
              </AlertDialog.Description>
              <Flex gap="3" mt="4" justify="end">
                <AlertDialog.Cancel><Button variant="soft" color="gray">Keep it</Button></AlertDialog.Cancel>
                <AlertDialog.Action><Button color="red" onClick={remove}>Remove</Button></AlertDialog.Action>
              </Flex>
            </AlertDialog.Content>
          </AlertDialog.Root>
        </Flex>
        {removeError && <Problem message={removeError} />}
        {removal?.step === "merge" && <Text size="2">Review and approve <a href={removal.proposalUrl} target="_blank" rel="noreferrer">the proposed change</a> before it takes effect (pull request), then remove the storage again to forget the credentials.</Text>}
        {removal?.step === "removed" && <Text size="2">The credentials were set aside. Choose storage again below once the page refreshes.</Text>}
      </Flex>
    </Card>
  );
}

function StorageReady({ tier, done }: { tier: Tier; done: StorageResult }) {
  return (
    <Callout.Root color="green"><Callout.Text>
      {tier === "scheduled"
        ? <>Storage <Code>{done.bucket}</Code> is ready and its credentials are stored securely. Review and approve <a href={done.proposalUrl} target="_blank" rel="noreferrer">the proposed change</a> before scheduled backups start (pull request).</>
        : <>Storage <Code>{done.bucket}</Code> is ready for automatic copies. Choose Sync, which keeps copying changes automatically, for an item on the Stored data tab.</>}
    </Callout.Text></Callout.Root>
  );
}

type StorageFormProps = { tier: Tier; canReuse: boolean } & Pick<ReturnType<typeof useStorageSetup>, "form" | "setForm" | "set" | "accounts" | "busy" | "error" | "submit" | "cancel">;

function StorageForm({ tier, canReuse, form, setForm, set, accounts, busy, error, submit, cancel }: StorageFormProps) {
  const provider = form.same ? "same" : form.provider ?? "r2";
  return (
    <form onSubmit={submit}>
      <Flex direction="column" gap="3" style={{ maxWidth: 520 }}>
        <div>
          <Text as="div" size="2" weight="medium" mb="1">Provider</Text>
          <Select.Root value={provider} onValueChange={(value) => (value === "same" ? setForm({ tier, same: true }) : setForm({ tier, provider: value as "r2" | "s3" | "azure" }))}>
            <Select.Trigger />
            <Select.Content>
              {canReuse && <Select.Item value="same">Same as scheduled backups</Select.Item>}
              <Select.Item value="r2">Cloudflare R2 (the bucket is made for you)</Select.Item>
              <Select.Item value="s3">S3-compatible: AWS, Google Cloud, others</Select.Item>
              <Select.Item value="azure">Azure Blob Storage</Select.Item>
            </Select.Content>
          </Select.Root>
        </div>
        {(PROVIDER_FIELDS[provider] ?? []).map((spec) => <StorageField key={spec.key} spec={spec} form={form} set={set} />)}
        {provider === "same" && <Text size="2" color="gray">Automatic copies will use the same storage as scheduled backups, in a separate folder with a separate encryption password.</Text>}
        {accounts && <AccountSelect accounts={accounts} value={form.accountId ?? ""} onChange={(accountId) => set({ accountId })} />}
        {error && <Problem message={error} />}
        <Flex gap="2">
          <Button type="submit" loading={busy} disabled={accounts !== null && !form.accountId}>{tier === "scheduled" ? "Save and propose backup setup" : "Save"}</Button>
          <Button type="button" variant="soft" color="gray" onClick={cancel}>Cancel</Button>
        </Flex>
      </Flex>
    </form>
  );
}

function StorageField({ spec, form, set }: { spec: FieldSpec; form: StorageRequest; set: (patch: Partial<StorageRequest>) => void }) {
  return (
    <div>
      <Text as="div" size="2" weight="medium" mb="1">{spec.label}</Text>
      <TextField.Root type={spec.secret ? "password" : "text"} value={String(form[spec.key] ?? "")} onChange={(event) => set({ [spec.key]: event.target.value })} autoComplete="off" spellCheck={false} placeholder={spec.placeholder} />
      {spec.hint && <Text as="div" size="1" color="gray" mt="1">{spec.hint}</Text>}
    </div>
  );
}

function AccountSelect({ accounts, value, onChange }: { accounts: CloudflareAccount[]; value: string; onChange: (id: string) => void }) {
  return (
    <div>
      <Text as="div" size="2" weight="medium" mb="1">Cloudflare account</Text>
      <Select.Root value={value} onValueChange={onChange}>
        <Select.Trigger placeholder="Choose an account" />
        <Select.Content>{accounts.map((account) => <Select.Item key={account.id} value={account.id}>{account.name}</Select.Item>)}</Select.Content>
      </Select.Root>
    </div>
  );
}
