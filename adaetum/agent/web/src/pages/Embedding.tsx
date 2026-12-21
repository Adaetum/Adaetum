import { Button, Callout, Code, Flex, Text, TextField } from "@radix-ui/themes";
import { Check, CircleAlert } from "lucide-react";
import { useEffect, useState } from "react";
import {
  ChooseSection,
  ErrorCallout,
  ExternalConfirm,
  InUseCard,
  OptionCard,
  SettingsGate,
  TestFailure,
  TestUseButtons,
} from "../components/ai/SettingsPageParts";
import { PageHeader } from "../components/PageHeader";
import { useToken } from "../lib/auth";
import { EmbeddingConfig, EmbeddingKind, EmbeddingState, TestResult, fetchEmbedding, reembed, saveEmbedding, testEmbedding } from "../lib/embeddingApi";
import { plural } from "../lib/format";
import { useSettingsPage } from "../lib/useSettingsPage";

type Busy = "test" | "save" | "reembed";

const OPTIONS: { kind: EmbeddingKind; title: string; blurb: string }[] = [
  {
    kind: "service",
    title: "The embedding service in the cluster (recommended)",
    blurb: "A small separate program that understands meaning. It keeps nothing, so Kubernetes can move it to another server if one fails. Nothing leaves the cluster.",
  },
  {
    kind: "openai",
    title: "Another service",
    blurb: "Any outside service that speaks the OpenAI embeddings format. What you remember is sent to it, so it asks you to confirm.",
  },
  {
    kind: "builtin",
    title: "Built in (for trying things out)",
    blurb: "Matches words, not meaning: “disk” will not find “storage”. Needs nothing installed.",
  },
  {
    kind: "none",
    title: "Off",
    blurb: "Memories are found by keyword only.",
  },
];

// The form's values and what changes them. Typing in a field or choosing another kind
// clears the last test, since it no longer describes what would be saved.
function useEmbeddingForm() {
  const page = useSettingsPage<EmbeddingState, Busy>(fetchEmbedding);
  const { load } = page;
  const token = useToken();
  const [kind, setKind] = useState<EmbeddingKind>("service");
  const [url, setUrl] = useState("");
  const [model, setModel] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [test, setTest] = useState<TestResult | null>(null);

  // Start the form at what is in use, once.
  useEffect(() => {
    void load().then((loaded) => {
      if (!loaded) return;
      setKind(loaded.config.kind);
      setUrl(loaded.config.url || loaded.defaultService);
      setModel(loaded.config.model || "");
    });
  }, [load, token]);

  const edit = (setter: (value: string) => void) => (value: string) => {
    setter(value);
    setTest(null);
  };
  const choose = (value: string) => {
    setKind(value as EmbeddingKind);
    setTest(null);
    setConfirm(false);
  };
  const candidate = (): EmbeddingConfig => ({ kind, url: kind === "service" || kind === "openai" ? url.trim() : undefined, model: kind === "openai" ? model.trim() : undefined });

  return { page, token, kind, url, model, confirm, test, setConfirm, setTest, choose, candidate, editUrl: edit(setUrl), editModel: edit(setModel) };
}

// Embedding is where you choose what turns your memories into something searchable by
// meaning: the dedicated service in the cluster, another service, or nothing. Every
// choice is tested before it is used, and a change never loses a memory.
export function Embedding() {
  const form = useEmbeddingForm();
  const { state, error, needsSignIn, load } = form.page;
  return (
    <>
      <PageHeader title="Embedding" description="What turns your memories into something searchable by meaning." />
      <SettingsGate needsSignIn={needsSignIn} rejected={form.token !== ""} onSignedIn={() => void load()} ready={!!state} error={error}>
        {state && <EmbeddingBody state={state} form={form} />}
      </SettingsGate>
    </>
  );
}

function EmbeddingBody({ state, form }: { state: EmbeddingState; form: ReturnType<typeof useEmbeddingForm> }) {
  const { page, kind, test, confirm, candidate } = form;
  const { busy, error, notice, load, run, setNotice } = page;
  const external = !!test?.external || kind === "openai";

  return (
    <Flex direction="column" gap="5">
      <InUseCard heading={state.enabled ? state.model : "Off (keyword search only)"}>
        <StatusLine status={state.status} />
      </InUseCard>

      {state.staleVectors > 0 && (
        <StaleNotice
          count={state.staleVectors}
          disabled={busy !== null || !state.enabled}
          onReembed={() => void run("reembed", async () => {
            const queued = await reembed();
            setNotice(`${plural(queued, "memory", "memories")} queued. It happens in the background.`);
            await load();
          })}
        />
      )}
      {notice && <Text size="2" color="green">{notice}</Text>}

      <ChooseSection
        value={kind}
        onValueChange={form.choose}
        ariaLabel="Where embeddings come from"
        options={OPTIONS.map((option) => {
          const unavailable = option.kind === "openai" && !state.keyAvailable;
          return (
            <OptionCard
              key={option.kind}
              value={option.kind}
              label={option.title}
              title={option.title}
              hint={option.blurb}
              disabled={unavailable}
              style={{ opacity: unavailable ? 0.65 : 1 }}
            >
              {unavailable && (
                <Text size="1" color="gray">
                  Not available: this agent was started without an API key for outside services (<Code variant="ghost">-embedder-key-file</Code>).
                </Text>
              )}
              {kind === option.kind && (option.kind === "service" || option.kind === "openai") && (
                <ServiceFields kind={option.kind} defaultService={state.defaultService} form={form} />
              )}
            </OptionCard>
          );
        })}
        footer={
          <>
            {error && <ErrorCallout>{error}</ErrorCallout>}
            {test && <TestCard result={test} />}
            {external && (
              <ExternalConfirm checked={confirm} onChange={form.setConfirm} label="I understand what I remember will be sent to this service">
                I understand that what I remember will be sent to this service, outside the cluster.
              </ExternalConfirm>
            )}
            <TestUseButtons
              busy={busy}
              blocked={external && !confirm}
              onTest={() => void run("test", async () => form.setTest(await testEmbedding(candidate())))}
              onUse={() => void run("save", async () => {
                await saveEmbedding(candidate(), confirm);
                setNotice("Saved. It is in use now.");
                form.setTest(null);
                await load();
              })}
            />
            <Text size="1" color="gray">“Use this” tests first and only switches if it works, so a typo cannot leave you without search.</Text>
          </>
        }
      />
    </Flex>
  );
}

function StatusLine({ status }: { status: EmbeddingState["status"] }) {
  return (
    <Text size="2" color="gray">
      {status.embedded} of {plural(status.total, "memory", "memories")} searchable by meaning
      {status.queued > 0 ? `, ${status.queued} waiting` : ""}
      {status.failed > 0 ? `, ${status.failed} gave up` : ""}.
      {status.degraded && status.lastError ? ` Last problem: ${status.lastError}.` : ""}
    </Text>
  );
}

// Memories made searchable by an older setup don't count until they are embedded again.
function StaleNotice({ count, disabled, onReembed }: { count: number; disabled: boolean; onReembed: () => void }) {
  const one = count === 1;
  return (
    <Callout.Root color="amber" highContrast role="status">
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>
        {plural(count, "memory", "memories")} {one ? "was" : "were"} made searchable by a different
        setup, so {one ? "it doesn't" : "they don't"} count for meaning search now. Re-embedding makes them searchable again
        with what is in use.{" "}
        <Button size="1" variant="soft" disabled={disabled} onClick={onReembed}>Re-embed memories</Button>
      </Callout.Text>
    </Callout.Root>
  );
}

// The address (and, for another service, the model) under the chosen kind.
function ServiceFields({ kind, defaultService, form }: { kind: "service" | "openai"; defaultService: string; form: ReturnType<typeof useEmbeddingForm> }) {
  return (
    <Flex direction="column" gap="2" mt="2">
      <TextField.Root value={form.url} onChange={(event) => form.editUrl(event.target.value)} placeholder={kind === "service" ? defaultService : "https://…/v1/embeddings"} aria-label="Service address" spellCheck={false} />
      {kind === "openai" && (
        <TextField.Root value={form.model} onChange={(event) => form.editModel(event.target.value)} placeholder="Model name, for example text-embedding-3-small" aria-label="Model name" spellCheck={false} />
      )}
    </Flex>
  );
}

function scoreSummary(result: TestResult): string {
  const scores = `${result.related.toFixed(2)} against ${result.unrelated.toFixed(2)} for an unrelated one.`;
  return result.semantic
    ? `It understands meaning: two sentences about a failing disk scored ${result.related.toFixed(2)}, against ${result.unrelated.toFixed(2)} for an unrelated one.`
    : `It matches words, not meaning: related sentences scored ${scores}`;
}

function TestCard({ result }: { result: TestResult }) {
  if (!result.ok) return <TestFailure error={result.error} />;
  const off = result.model === "none";
  return (
    <Callout.Root color={result.semantic || off ? "green" : "amber"} role="status">
      <Callout.Icon>{result.semantic ? <Check size={16} /> : <CircleAlert size={16} />}</Callout.Icon>
      <Callout.Text>
        {off
          ? "Embedding would be off."
          : <>It works: <Code variant="ghost">{result.model}</Code>, {result.dim} numbers per memory, {result.latencyMs} ms. {scoreSummary(result)}</>}
      </Callout.Text>
    </Callout.Root>
  );
}
